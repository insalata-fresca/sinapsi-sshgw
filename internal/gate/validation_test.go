package gate

import (
	"fmt"
	"strings"
	"testing"
)

func TestSshgwValidationTests(t *testing.T) {
	remote := func(s *string) string { return ValidatePath(s, "remotePath") }
	local := func(s *string) string { return ValidatePath(s, "localPath") }

	groups := []struct {
		name     string
		validate func(*string) string
		want     string
		inputs   []*string
	}{
		{"connection", ValidateConnectionName, "", stringPointers("alpha", "beta-01", "prod_node.2")},
		{"connection", ValidateConnectionName, "connectionName is required", append(stringPointers("", "   "), nil)},
		{"connection", ValidateConnectionName, "connectionName too long (129 chars; max 128)", stringPointers(strings.Repeat("a", 129))},
		{"connection", ValidateConnectionName, "connectionName contains control characters", stringPointers("bad\nname", "bad\tname", "bad\rname", "bad\x00name")},
		{"command", ValidateCommand, "", stringPointers("uptime", "df -h", "cat /etc/os-release", "systemctl status nginx")},
		{"command", ValidateCommand, "cmdString is required", append(stringPointers("", "   "), nil)},
		{"command", ValidateCommand, "cmdString too long (8193 chars; max 8192)", stringPointers(strings.Repeat("x", 8193))},
		{"command", ValidateCommand, "cmdString contains control characters or newlines", stringPointers("uptime\nrm -rf /", "cmd\twith-tab", "cmd\rwith-cr", "cmd\x00with-nul")},
		{"remotePath", remote, "", stringPointers("/var/log/syslog", "/etc/os-release", "relative/still/passes/this/layer")},
		{"remotePath", remote, "remotePath is required", append(stringPointers("", "   "), nil)},
		{"localPath", local, "localPath is required", stringPointers("")},
		{"remotePath", remote, "remotePath too long (4097 chars; max 4096)", stringPointers("/" + strings.Repeat("a", 4096))},
		{"remotePath", remote, "remotePath contains control characters or newlines", stringPointers("/var/log/\nsyslog", "/var/log/\tsyslog", "/var/log/\rsyslog", "/var/log/\x00syslog")},
		{"remotePath", remote, "remotePath must not start with '-'", stringPointers("-rf", "--force", "-/etc/passwd")},
		{"directory", ValidateDirectory, "", append(stringPointers("", "/srv", "/srv/app", "/var/log/nginx", "/opt/a-b_c.d/1"), nil)},
		{"directory", ValidateDirectory, "directory must be an absolute path", stringPointers("relative/dir", "srv", "./srv")},
		{"directory", ValidateDirectory, "directory contains control characters or newlines", stringPointers("/srv/\ndir", "/srv/\tdir", "/srv/\x00dir")},
		{"directory", ValidateDirectory, "directory too long (4097 chars; max 4096)", stringPointers("/" + strings.Repeat("a", 4096))},
	}

	var count int
	for _, group := range groups {
		for _, input := range group.inputs {
			count++
			if got := group.validate(input); got != group.want {
				t.Errorf("%s: validation = %q, want %q", group.name, got, group.want)
			}
		}
	}
	for _, tc := range []struct {
		dir string
		bad rune
	}{
		{"/srv; rm -rf /", ';'}, {"/srv && x", ' '}, {"/srv|x", '|'}, {"/srv/$(x)", '$'},
		{"/srv/\x60x\x60", '\x60'}, {"/srv/a b", ' '}, {"/srv/*", '*'}, {"/srv/a?b", '?'}, {"/srv/~root", '~'},
		{"/srv/a\\b", '\\'}, {"/srv/{a,b}", '{'}, {"/srv/[a]", '['}, {"/srv/a>b", '>'}, {"/srv/a<b", '<'},
		{"/srv/a#b", '#'}, {"/srv/a!b", '!'}, {"/srv/a\"b", '"'}, {"/srv/a'b", '\''},
	} {
		count++
		want := fmt.Sprintf("directory must not contain shell metacharacters (found '%c')", tc.bad)
		if got := ValidateDirectory(&tc.dir); got != want {
			t.Errorf("ValidateDirectory(%q) = %q, want %q", tc.dir, got, want)
		}
	}
	t.Logf("%d ported validator cases", count)
}

func stringPointers(values ...string) []*string {
	pointers := make([]*string, 0, len(values))
	for _, value := range values {
		pointers = append(pointers, &value)
	}
	return pointers
}
