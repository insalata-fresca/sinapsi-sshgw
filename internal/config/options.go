package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultServerRegistryPath = "/etc/sshgw/servers.json"

	DefaultConnectTimeoutMs      = 10_000
	MaxConnectTimeoutMs          = 120_000
	DefaultCommandTimeoutMs      = 30_000
	MaxCommandTimeoutMs          = 600_000
	DefaultCommandMaxOutputBytes = 8 << 20
	MaxCommandMaxOutputBytes     = 64 << 20
	DefaultMaxConcurrentCommands = 16
	MaxConcurrentCommands        = 64

	DefaultApprovedStartWindowMs = 20_000
	MaxApprovedStartWindowMs     = 120_000

	DefaultReadFileDefaultMaxBytes = 262_144
	MaxReadFileDefaultMaxBytes     = 16_777_216
	DefaultReadFileHardMaxBytes    = 2_097_152
	MaxReadFileHardMaxBytes        = 67_108_864

	configFileEnv    = "SSHGW_CONFIG_FILE"
	connectEnv       = "SSHGW_CONNECT_TIMEOUT_MS"
	commandEnv       = "SSHGW_COMMAND_TIMEOUT_MS"
	commandOutputEnv = "SSHGW_COMMAND_MAX_OUTPUT_BYTES"
	concurrentEnv    = "SSHGW_MAX_CONCURRENT_COMMANDS"
	defaultCapEnv    = "SSHGW_READFILE_DEFAULT_MAX_BYTES"
	hardCapEnv       = "SSHGW_READFILE_HARD_MAX_BYTES"
	requirePinEnv    = "SSHGW_REQUIRE_HOST_KEY_PIN"
	startWindowEnv   = "SSHGW_APPROVED_START_WINDOW_MS"
)

type Options struct {
	ServerRegistryPath      string
	ConnectTimeoutMs        int
	CommandTimeoutMs        int
	CommandMaxOutputBytes   int
	MaxConcurrentCommands   int
	ReadFileDefaultMaxBytes int
	ReadFileHardMaxBytes    int
	RequireHostKeyPin       bool
	// ApprovedStartWindowMs limits, from the arrival of the request, how late
	// an approved command may still start.
	ApprovedStartWindowMs int
}

func Defaults() Options {
	return Options{
		ServerRegistryPath:      DefaultServerRegistryPath,
		ConnectTimeoutMs:        DefaultConnectTimeoutMs,
		CommandTimeoutMs:        DefaultCommandTimeoutMs,
		CommandMaxOutputBytes:   DefaultCommandMaxOutputBytes,
		MaxConcurrentCommands:   DefaultMaxConcurrentCommands,
		ReadFileDefaultMaxBytes: DefaultReadFileDefaultMaxBytes,
		ReadFileHardMaxBytes:    DefaultReadFileHardMaxBytes,
		ApprovedStartWindowMs:   DefaultApprovedStartWindowMs,
	}
}

func FromEnvironment() (Options, error) {
	opts := Defaults()
	if path := os.Getenv(configFileEnv); path != "" {
		opts.ServerRegistryPath = path
	}
	for _, opt := range opts.numericOptions() {
		if raw := os.Getenv(opt.env); raw != "" {
			value, err := strconv.Atoi(strings.Trim(raw, " \t\n\v\f\r"))
			if err != nil {
				return Options{}, opt.invalid()
			}
			*opt.value = value
		}
	}
	if raw := os.Getenv(requirePinEnv); raw != "" {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "1", "true", "yes", "on":
			opts.RequireHostKeyPin = true
		case "0", "false", "no", "off":
			opts.RequireHostKeyPin = false
		default:
			return Options{}, fmt.Errorf("%s: expected a boolean (1/0, true/false, yes/no, on/off)", requirePinEnv)
		}
	}
	if err := opts.Validate(); err != nil {
		return Options{}, err
	}
	return opts, nil
}

// Validate applies the same bounds to environment and programmatically supplied options.
func (o Options) Validate() error {
	for _, opt := range o.numericOptions() {
		if *opt.value < 1 || *opt.value > opt.ceiling {
			return opt.invalid()
		}
	}
	if o.ReadFileDefaultMaxBytes > o.ReadFileHardMaxBytes {
		return fmt.Errorf("%s (%d) must not exceed %s (%d)",
			defaultCapEnv, o.ReadFileDefaultMaxBytes, hardCapEnv, o.ReadFileHardMaxBytes)
	}
	return nil
}

type numericOption struct {
	env     string
	value   *int
	ceiling int
}

func (o *Options) numericOptions() []numericOption {
	return []numericOption{
		{defaultCapEnv, &o.ReadFileDefaultMaxBytes, MaxReadFileDefaultMaxBytes},
		{hardCapEnv, &o.ReadFileHardMaxBytes, MaxReadFileHardMaxBytes},
		{connectEnv, &o.ConnectTimeoutMs, MaxConnectTimeoutMs},
		{commandEnv, &o.CommandTimeoutMs, MaxCommandTimeoutMs},
		{commandOutputEnv, &o.CommandMaxOutputBytes, MaxCommandMaxOutputBytes},
		{concurrentEnv, &o.MaxConcurrentCommands, MaxConcurrentCommands},
		{startWindowEnv, &o.ApprovedStartWindowMs, MaxApprovedStartWindowMs},
	}
}

func (o numericOption) invalid() error {
	return fmt.Errorf("%s: expected an integer in 1..%d", o.env, o.ceiling)
}
