package gate

import (
	"path"
	"regexp"
	"strings"
)

var uploadPath = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)

// AllowsUpload adds write restrictions even when a read allowlist would
// override a global deny or a read-only virtual device exception.
func (p *ReadFilePolicy) AllowsUpload(dest string) bool {
	if len(dest) > 4096 || !uploadPath.MatchString(dest) || path.Clean(dest) != dest || dest == "/" {
		return false
	}
	canonical, reason := p.Evaluate(dest)
	if reason != "" || canonical != dest {
		return false
	}
	key := globKey(dest)
	return !matchesAny(globalDeny, key) && !matchesAny(p.deny, key) &&
		!matchesAny(protectedPaths, key) &&
		key != "/proc" && !strings.HasPrefix(key, "/proc/") &&
		key != "/sys" && !strings.HasPrefix(key, "/sys/")
}
