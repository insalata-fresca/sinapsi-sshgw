package config

import (
	"strconv"
	"strings"
	"testing"
)

func TestFromEnvironment(t *testing.T) {
	for _, key := range []string{configFileEnv, connectEnv, commandEnv, commandOutputEnv, defaultCapEnv, hardCapEnv, requirePinEnv, startWindowEnv} {
		t.Setenv(key, "")
	}
	defaults := Options{"/etc/sshgw/servers.json", 10000, 30000, 8 << 20, 16, 262144, 2097152, false, 20000}
	tests := []struct {
		name string
		env  map[string]string
		want Options
	}{
		{"defaults_apply_when_unset", nil, defaults},
		{"env_overrides_are_honoured", map[string]string{
			configFileEnv: "/custom/servers.json", connectEnv: "5000", hardCapEnv: "1048576",
		}, Options{"/custom/servers.json", 5000, 30000, 8 << 20, 16, 262144, 1048576, false, 20000}},
		{"every_numeric_var_is_bound_from_env", map[string]string{
			connectEnv: "1111", commandEnv: "2222", defaultCapEnv: "3333", hardCapEnv: "44444",
		}, Options{defaults.ServerRegistryPath, 1111, 2222, 8 << 20, 16, 3333, 44444, false, 20000}},
		{"at_exact_connect_ceiling", map[string]string{connectEnv: strconv.Itoa(MaxConnectTimeoutMs)},
			Options{defaults.ServerRegistryPath, MaxConnectTimeoutMs, 30000, 8 << 20, 16, 262144, 2097152, false, 20000}},
		{"at_exact_command_ceiling", map[string]string{commandEnv: strconv.Itoa(MaxCommandTimeoutMs)},
			Options{defaults.ServerRegistryPath, 10000, MaxCommandTimeoutMs, 8 << 20, 16, 262144, 2097152, false, 20000}},
		{"default_cap_equal_to_hard_cap_is_accepted", map[string]string{defaultCapEnv: "524288", hardCapEnv: "524288"},
			Options{defaults.ServerRegistryPath, 10000, 30000, 8 << 20, 16, 524288, 524288, false, 20000}},
		{"require_host_key_pin_defaults_off", nil, defaults},
		{"start_window_is_bound_from_env", map[string]string{startWindowEnv: "5000"},
			Options{defaults.ServerRegistryPath, 10000, 30000, 8 << 20, 16, 262144, 2097152, false, 5000}},
		{"at_exact_output_ceiling", map[string]string{commandOutputEnv: "67108864"},
			Options{defaults.ServerRegistryPath, 10000, 30000, 64 << 20, 16, 262144, 2097152, false, 20000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			opts, err := FromEnvironment()
			if opts != tt.want || err != nil {
				t.Fatalf("FromEnvironment() = %+v, %v; want %+v", opts, err, tt.want)
			}
		})
	}

	numeric := []struct {
		key      string
		negative string
		ceiling  int
	}{
		{connectEnv, "-1", MaxConnectTimeoutMs},
		{commandEnv, "-5000", MaxCommandTimeoutMs},
		{commandOutputEnv, "-1", MaxCommandMaxOutputBytes},
		{defaultCapEnv, "-100", MaxReadFileDefaultMaxBytes},
		{hardCapEnv, "-1", MaxReadFileHardMaxBytes},
		{startWindowEnv, "-1", MaxApprovedStartWindowMs},
	}
	for _, tt := range numeric {
		for _, bad := range []string{"not-a-number", "0", tt.negative, strconv.Itoa(tt.ceiling + 1)} {
			t.Run(tt.key+"/"+bad, func(t *testing.T) {
				t.Setenv(tt.key, bad)
				if _, err := FromEnvironment(); err == nil || !strings.Contains(err.Error(), tt.key) {
					t.Fatalf("FromEnvironment() error = %v; want error naming %s", err, tt.key)
				}
			})
		}
	}

	t.Run("default_cap_exceeding_hard_cap_is_rejected_naming_both_vars", func(t *testing.T) {
		t.Setenv(defaultCapEnv, "1048576")
		t.Setenv(hardCapEnv, "524288")
		if _, err := FromEnvironment(); err == nil || !strings.Contains(err.Error(), defaultCapEnv) || !strings.Contains(err.Error(), hardCapEnv) {
			t.Fatalf("FromEnvironment() error = %v; want error naming both cap variables", err)
		}
	})

	for _, tt := range []struct {
		value string
		want  bool
	}{
		{"1", true}, {"true", true}, {"TRUE", true}, {"yes", true}, {"on", true},
		{"0", false}, {"false", false}, {"no", false}, {"off", false},
	} {
		t.Run("require_host_key_pin/"+tt.value, func(t *testing.T) {
			t.Setenv(requirePinEnv, tt.value)
			opts, err := FromEnvironment()
			if err != nil || opts.RequireHostKeyPin != tt.want {
				t.Fatalf("RequireHostKeyPin = %v, %v; want %v", opts.RequireHostKeyPin, err, tt.want)
			}
		})
	}
	t.Run("invalid_require_host_key_pin_names_variable", func(t *testing.T) {
		t.Setenv(requirePinEnv, "maybe")
		if _, err := FromEnvironment(); err == nil || !strings.Contains(err.Error(), requirePinEnv) {
			t.Fatalf("FromEnvironment() error = %v; want error naming %s", err, requirePinEnv)
		}
	})
}

func TestConcurrentCommandBounds(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want int
	}{
		{"", 16}, {"1", 1}, {" 64 ", 64}, {"0", 0}, {"65", 0}, {"invalid", 0}, {" ", 0},
	} {
		t.Run(c.raw, func(t *testing.T) {
			t.Setenv(concurrentEnv, c.raw)
			opts, err := FromEnvironment()
			if (err != nil) != (c.want == 0) || opts.MaxConcurrentCommands != c.want {
				t.Fatalf("got %d, %v; want %d", opts.MaxConcurrentCommands, err, c.want)
			}
		})
	}
}
