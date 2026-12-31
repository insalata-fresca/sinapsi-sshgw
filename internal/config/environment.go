package config

import (
	"errors"
	"fmt"
	"strings"
)

// CheckEnvironment lists all gateway settings, including removed names that
// have a dedicated migration error. Never include a setting's value in errors.
func CheckEnvironment(env []string) error {
	var problems []error
	for _, item := range env {
		name, value, _ := strings.Cut(item, "=")
		if !strings.HasPrefix(name, "SSHGW_") {
			continue
		}
		switch name {
		case configFileEnv, connectEnv, commandEnv, commandOutputEnv, concurrentEnv, defaultCapEnv, hardCapEnv, requirePinEnv, startWindowEnv,
			identityPeerEnv, identityCallerHeaderEnv, identityRoleHeaderEnv, identityRoleEnv,
			approverEnv, approverURLEnv, approverTokenFileEnv,
			clientTokenFileEnv, clientCallerEnv,
			"SSHGW_SITE_FILE", "SSHGW_MCP_HOST", "SSHGW_MCP_PORT", "SSHGW_RULES",
			"SSHGW_CORE", "SSHGW_CORE_PATH", "SSHGW_CORE_SHA256", "SSHGW_CORE_TIMEOUT_MS", "SSHGW_CORE_COMPARE",
			"SSHGW_AUTHZ_NATS_SEED_PATH", "SSHGW_AUTHZ_NATS_NKEY", "SSHGW_AUTHZ_EVENT_SOURCE",
			"SSHGW_AUDIT_FILE", "SSHGW_AUDIT_SINK",
			"SSHGW_SUBJECT_PREFIX", "SSHGW_UPLOAD_EMIT_LOG_MARKER",
			"SSHGW_UPLOAD_ADDR", "SSHGW_UPLOAD_PEP_IP", "SSHGW_UPLOAD_MAX_BYTES", "SSHGW_UPLOAD_TTL_SECONDS",
			"SSHGW_UPLOAD_TLS_CERT", "SSHGW_UPLOAD_TLS_KEY", "SSHGW_UPLOAD_CLIENT_CA",
			"SSHGW_OPENCLOUD_HOST", "SSHGW_OPENCLOUD_CA":
		case "SSHGW_AUTHZ_MODE":
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "", "enforce", "shadow": // Startup gives shadow its own migration error.
			default:
				problems = append(problems, errors.New("SSHGW_AUTHZ_MODE: expected enforce"))
			}
		default:
			problems = append(problems, fmt.Errorf("unknown setting %q", name))
		}
	}
	return errors.Join(problems...)
}
