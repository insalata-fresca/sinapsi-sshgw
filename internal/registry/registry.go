package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
)

type ReadFilePolicyConfig struct {
	Allow []string
	Deny  []string
}

var auditTarget = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type ServerEntry struct {
	Writable               bool
	WriteAllow             []string
	WriteRuns              []WriteRun
	WriteRoots             []string
	WriteUnits             []string
	WriteDenyTokens        []string
	SiteDeniedWords        []string
	excludedAddresses      map[netip.Addr]bool
	writePolicySet         bool
	Disks                  []string
	UploadPaths            []string
	UploadEventTarget      string
	Name                   string
	Host                   string
	Port                   int
	Username               string
	PrivateKey             string
	Certificate            string
	Pty                    bool
	Whitelist              string // Legacy registry field. It has no authorization effect.
	ReadFilePolicy         *ReadFilePolicyConfig
	HostKeyFingerprints    []string
	hostNull, usernameNull bool
}

// HasWritePolicy distinguishes an explicit rollback to false from a
// legacy registry that has never used per-server write controls.
func (e ServerEntry) HasWritePolicy() bool { return e.writePolicySet }

// DisplayHost preserves explicit null from the registry's JSON wire format.
func (e ServerEntry) DisplayHost() *string {
	if e.hostNull {
		return nil
	}
	return &e.Host
}

// DisplayUsername preserves explicit null from the registry's JSON wire format.
func (e ServerEntry) DisplayUsername() *string {
	if e.usernameNull {
		return nil
	}
	return &e.Username
}

// Registry indexes names exactly as configured and preserves their input order.
type Registry struct {
	entries []ServerEntry
	byName  map[string]int
}

func Load(path, sitePath string) (*Registry, error) {
	reg, err := LoadOffline(path, sitePath)
	if err != nil {
		return nil, err
	}
	if err := reg.Resolve(); err != nil {
		return nil, err
	}
	return reg, nil
}

func LoadOffline(path, sitePath string) (*Registry, error) {
	site, err := loadSite(sitePath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	reg, err := site.ParseJSON(data)
	if err != nil {
		return nil, fmt.Errorf("registry %q: %w", path, err)
	}
	return reg, nil
}

func (reg *Registry) Resolve() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return reg.resolve(ctx, net.DefaultResolver.LookupNetIP)
}

// Resolve every hostname before serving traffic, including read-only and
// upload-only entries. Reject mixed answers as well as direct aliases.
func (r *Registry) resolve(ctx context.Context, lookup func(context.Context, string, string) ([]netip.Addr, error)) error {
	for _, e := range r.entries {
		if e.Host == "" {
			continue
		}
		addrs, err := lookup(ctx, "ip", e.Host)
		if err != nil || len(addrs) == 0 {
			return fmt.Errorf("cannot resolve SSH target %q", e.Name)
		}
		for _, addr := range addrs {
			if e.ExcludedAddress(addr) {
				return fmt.Errorf("server %q resolves to an excluded address", e.Name)
			}
		}
	}
	return nil
}

func (p SitePolicy) ParseJSON(data []byte) (*Registry, error) {
	if p.addresses == nil {
		return nil, fmt.Errorf("site exclusions are required")
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, fmt.Errorf("registry must be a server array")
	}
	reg := &Registry{byName: make(map[string]int, len(raw))}
	var problems []error
	for i, item := range raw {
		entry, err := parseEntry(item)
		if err != nil {
			problems = append(problems, fmt.Errorf("server entry %d %q: %w", i, entry.Name, err))
			continue
		}
		if p.excludedTarget(entry.Name) || p.excludedTarget(entry.Host) || p.excludedTarget(entry.UploadEventTarget) {
			problems = append(problems, fmt.Errorf("server entry %d: excluded target", i))
			continue
		}
		if strings.TrimSpace(entry.Name) == "" {
			continue
		}
		if entry.Writable && (entry.WriteRoots == nil || entry.WriteUnits == nil) {
			problems = append(problems, fmt.Errorf("server entry %d %q: writable requires writeRoots and writeUnits arrays. Use [] for an empty list", i, entry.Name))
		}
		if entry.Writable && !auditTarget.MatchString(entry.Name) {
			problems = append(problems, fmt.Errorf("server entry %d %q: invalid write audit subject token. Use a name with 1 to 128 letters, digits, dashes or underscores", i, entry.Name))
		}
		if _, exists := reg.byName[entry.Name]; exists {
			problems = append(problems, fmt.Errorf("duplicate server name %q. Give each server a unique name", entry.Name))
			continue
		}
		entry.excludedAddresses = p.addresses
		entry.SiteDeniedWords = p.words
		reg.byName[entry.Name] = len(reg.entries)
		reg.entries = append(reg.entries, entry)
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return reg, nil
}

func (r *Registry) Get(name string) (ServerEntry, bool) {
	i, ok := r.byName[name]
	if !ok {
		return ServerEntry{}, false
	}
	return r.entries[i], true
}

func (r *Registry) All() []ServerEntry {
	return append([]ServerEntry(nil), r.entries...)
}

func parseEntry(raw json.RawMessage) (ServerEntry, error) {
	entry := ServerEntry{Port: 22, Username: "root"}
	err := decodeObject(raw, func(name string, value json.RawMessage) error {
		switch name {
		case "writable", "writeRuns", "writeAllow", "writeDenyTokens", "writeUnits", "writeRoots":
			entry.writePolicySet = true
		}
		switch name {
		case "name":
			return decodeString(value, &entry.Name)
		case "host":
			entry.hostNull = bytes.Equal(value, []byte("null"))
			return decodeString(value, &entry.Host)
		case "port":
			// System.Text.Json uses a signed 32-bit integer for port.
			port, err := decodeRequired[int32](value)
			entry.Port = int(port)
			return err
		case "username":
			entry.usernameNull = bytes.Equal(value, []byte("null"))
			return decodeString(value, &entry.Username)
		case "privateKey":
			return decodeString(value, &entry.PrivateKey)
		case "certificate":
			return decodeString(value, &entry.Certificate)
		case "writable":
			writable, err := decodeRequired[bool](value)
			entry.Writable = writable
			return err
		case "writeRuns":
			var err error
			entry.WriteRuns, err = parseRuns(value)
			return err
		case "disks", "writeAllow", "writeDenyTokens", "writeUnits", "writeRoots":
			values, err := parseStringList(value)
			if err != nil {
				return err
			}
			if values == nil {
				return fmt.Errorf("expected an array")
			}
			for _, v := range values {
				if v == "" {
					return fmt.Errorf("empty write policy entry. Use [] for an empty list")
				}
			}
			switch name {
			case "disks":
				entry.Disks = values
			case "writeAllow":
				entry.WriteAllow = values
			case "writeDenyTokens":
				entry.WriteDenyTokens = values
			case "writeUnits":
				entry.WriteUnits = values
			case "writeRoots":
				entry.WriteRoots = values
			}
		case "pty":
			pty, err := decodeRequired[bool](value)
			entry.Pty = pty
			return err
		case "whitelist":
			return decodeString(value, &entry.Whitelist)
		case "uploadPaths":
			paths, err := parseStringList(value)
			entry.UploadPaths = paths
			return err
		case "uploadEventTarget":
			return decodeString(value, &entry.UploadEventTarget)
		case "readFilePolicy":
			policy, err := parseReadFilePolicy(value)
			entry.ReadFilePolicy = policy
			return err
		case "hostKeyFingerprint":
			pins, err := parseFingerprints(value)
			entry.HostKeyFingerprints = pins
			return err
		default:
			return fmt.Errorf("unknown server field. Check spelling and case")
		}
		return nil
	})
	return entry, err
}

// Decode property names verbatim. Go struct unmarshalling also matches
// case-insensitively, which would accept fields ignored by the C# registry.
func decodeObject(raw json.RawMessage, visit func(string, json.RawMessage) error) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		if seen[name] {
			return fmt.Errorf("%s: duplicate field", name)
		}
		seen[name] = true
		if err := visit(name, value); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	_, err = d.Token()
	return err
}

func decodeString(raw json.RawMessage, dst *string) error {
	// Treat explicit null as empty.
	*dst = ""
	if err := json.Unmarshal(raw, dst); err != nil {
		return err
	}
	if strings.ContainsRune(*dst, utf8.RuneError) && !jsontext.ValidString(raw) {
		return fmt.Errorf("invalid Unicode in registry string")
	}
	return nil
}

func decodeRequired[T any](raw json.RawMessage) (T, error) {
	var value T
	if bytes.Equal(raw, []byte("null")) {
		return value, fmt.Errorf("expected a non-null value")
	}
	err := json.Unmarshal(raw, &value)
	return value, err
}

func parseReadFilePolicy(raw json.RawMessage) (*ReadFilePolicyConfig, error) {
	if bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var policy ReadFilePolicyConfig
	err := decodeObject(raw, func(name string, value json.RawMessage) error {
		switch name {
		case "allow":
			var err error
			policy.Allow, err = parseStringList(value)
			return err
		case "deny":
			var err error
			policy.Deny, err = parseStringList(value)
			return err
		default:
			return fmt.Errorf("unknown readFilePolicy field. Use allow or deny")
		}
	})
	return &policy, err
}

func parseFingerprints(raw json.RawMessage) ([]string, error) {
	if raw[0] == '"' {
		var pin string
		if err := decodeString(raw, &pin); err != nil {
			return nil, err
		}
		return []string{pin}, nil
	}
	return parseStringList(raw)
}

func parseStringList(raw json.RawMessage) ([]string, error) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	values := make([]string, 0, len(list))
	for i, item := range list {
		if bytes.Equal(item, []byte("null")) {
			return nil, fmt.Errorf("array entries must be non-null strings")
		}
		var value string
		if err := decodeString(item, &value); err != nil {
			return nil, fmt.Errorf("array entry %d: %w", i, err)
		}
		values = append(values, value)
	}
	return values, nil
}
