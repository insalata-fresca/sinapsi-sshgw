package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Keep these settings independent of user input and of the staging name.
// The working directory is the profile, both during validation and at runtime.
const profileEnv = `LISTEN_ADDR=127.0.0.1:9204
SSHGW_SITE_FILE=./site.json
SSHGW_CONFIG_FILE=./servers.json
SSHGW_REQUIRE_HOST_KEY_PIN=true
SSHGW_CORE=go
SSHGW_AUTHZ_MODE=enforce
SSHGW_APPROVER=none
SSHGW_UPLOAD_ADDR=
SSHGW_CLIENT_TOKEN_FILE=./client-token
`

const emptySite = `{
  "excludedServerNames": [],
  "excludedAddresses": [],
  "deniedWords": []
}
`

type profile struct {
	dir, alias, host, port, user, key, pin, readPath string
}

func runInit(args []string, in io.Reader, out io.Writer) error {
	p := profile{dir: "sshgw", port: "22"}
	flags := flag.NewFlagSet("sinapsi-sshgw init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	fields := []struct {
		name, prompt string
		dest         *string
	}{
		{"alias", "Server alias", &p.alias},
		{"host", "Host name or IP address", &p.host},
		{"port", "SSH port [22]", &p.port},
		{"user", "Dedicated SSH user", &p.user},
		{"key", "Local private key path (never paste the key)", &p.key},
		{"fingerprint", "Verified SHA-256 host fingerprint from console or administrator", &p.pin},
		{"read-path", "Absolute remote file path for read_file", &p.readPath},
	}
	flags.StringVar(&p.dir, "dir", p.dir, "New private directory")
	for _, field := range fields {
		flags.StringVar(field.dest, field.name, *field.dest, field.prompt)
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		flags.SetOutput(out)
		flags.Usage()
		return nil
	} else if err != nil || flags.NArg() != 0 {
		return errors.New("init: invalid arguments, see init --help")
	}
	prompt := true
	flags.Visit(func(f *flag.Flag) {
		if f.Name != "dir" {
			prompt = false
		}
	})
	if prompt {
		reader := bufio.NewScanner(in)
		for _, field := range fields {
			fmt.Fprint(out, field.prompt, ": ")
			if !reader.Scan() {
				return errors.New("init: incomplete input, supply all fields or use flags")
			}
			if field.name != "port" || reader.Text() != "" {
				*field.dest = reader.Text()
			}
		}
	}
	for _, field := range fields {
		if !cleanInput(*field.dest) {
			return fmt.Errorf("init: --%s is required and must be a single value without surrounding whitespace or control characters", field.name)
		}
	}
	if !cleanInput(p.dir) {
		return errors.New("init: use --dir with a new directory name")
	}
	if err := p.create(); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	fmt.Fprintf(out, "Created %q. Review site.json exclusions before connecting.\n", p.dir)
	fmt.Fprintln(out, "From that directory in a clean shell with sinapsi-sshgw on PATH:")
	fmt.Fprintln(out, "  set -a; . ./config.env; set +a")
	fmt.Fprintf(out, "  sinapsi-sshgw doctor --ssh %s\n  sinapsi-sshgw\n", p.alias)
	fmt.Fprintln(out, "MCP: http://127.0.0.1:9204/mcp with \"Authorization: Bearer <token>\", the token is in the new file client-token")
	return nil
}

func cleanInput(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func (p profile) create() error {
	if !aliasPattern.MatchString(p.alias) || !validHost(p.host) || strings.ContainsFunc(p.user, unicode.IsSpace) {
		return errors.New("supply a simple alias, DNS name or bare IP address, and SSH username")
	}
	port, err := strconv.Atoi(p.port)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("--port must be in 1..65535")
	}
	key, err := filepath.Abs(p.key)
	if err != nil {
		return err
	}
	if err := checkReadPath(p.readPath); err != nil {
		return err
	}
	servers, err := json.MarshalIndent([]map[string]any{{
		"name": p.alias, "host": p.host, "port": port, "username": p.user,
		"privateKey": key, "hostKeyFingerprint": p.pin, "writable": false,
		"readFilePolicy": map[string][]string{"allow": {p.readPath}, "deny": {}},
	}}, "", "  ")
	if err != nil {
		return err
	}

	dest := filepath.Clean(p.dir)
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".sshgw-init-")
	if err != nil {
		return err
	}
	defer func() {
		if stage != "" {
			_ = os.RemoveAll(stage)
		}
	}()
	// A new profile never answers a client without a token, so no later setup
	// step can fail and leave the listener open.
	token := make([]byte, 32)
	rand.Read(token) // never returns an error
	for name, data := range map[string]string{
		"site.json": emptySite, "servers.json": string(servers) + "\n", "config.env": profileEnv,
		"client-token": hex.EncodeToString(token) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(data), 0600); err != nil {
			return err
		}
	}

	// Exercise the complete check loader and local credentials with exactly
	// the generated settings. Never inherit a caller's core, rules or listeners.
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	check := exec.Command(bin, "doctor")
	check.Dir = stage
	check.Env = strings.Split(strings.TrimSpace(profileEnv), "\n")
	check.Stderr = os.Stderr
	if err := check.Run(); err != nil {
		return fmt.Errorf("offline validation failed: %w", err)
	}
	if err := publishProfile(stage, dest); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("destination already exists, choose a new --dir")
		}
		return fmt.Errorf("cannot publish a new directory atomically: %w", err)
	}
	stage = ""
	return nil
}

func checkReadPath(file string) error {
	if !path.IsAbs(file) || file == "/" || path.Clean(file) != file || len(file) > 256 {
		return errors.New("--read-path must be a clean absolute file path of at most 256 bytes")
	}
	r, err := rules.Builtin()
	if err != nil {
		return err
	}
	policy := r.Policy
	policy.Allow = []string{file}
	answer, err := core.Builtin().Ask(context.Background(), v.Request{Op: v.File, Path: file, Policy: policy, TableID: r.TableID})
	if err != nil || answer.Decision != v.Allow {
		return errors.New("--read-path must name a literal file allowed by the embedded policy")
	}
	return nil
}
