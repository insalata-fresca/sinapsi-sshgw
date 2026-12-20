package gate

import (
	"net/netip"
	"path"
	"regexp"
	"strings"
)

var (
	ipv4Literal    = regexp.MustCompile(`(?i)^(0x[0-9a-f]+|[0-9]+)(\.(0x[0-9a-f]+|[0-9]+)){0,3}$`)
	mappedIPv4     = regexp.MustCompile(`(?i)^\[?[:0]*:ffff:`)
	hostAssignment = regexp.MustCompile(`(?i)^-*(host|addr|address|ip|url|connect|hostname|proxy)=`)
	schemePrefix   = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:/+`)
	networkClients = words("curl wget ping ping6 nc ncat ssh telnet dig host nslookup traceroute mtr nmap")
)

// Only options that consume a separate non-host value belong here.
var clientValues = map[string]stringSet{
	"ping":       words("-c -i -s -t -W -w"),
	"ping6":      words("-c -i -s -t -W -w"),
	"curl":       words("-m --max-time --connect-timeout --retry --retry-delay --max-redirs -H --header -A --user-agent"),
	"wget":       wgetReadValues,
	"nc":         words("-w -p -i"),
	"ncat":       words("-w -p -i --wait --source-port"),
	"ssh":        words("-p -l -i -F"),
	"dig":        words("-p -t -c"),
	"host":       words("-W -R -t"),
	"traceroute": words("-m -q -w -p -f"),
	"mtr":        words("-c -i -m -P"),
	"nmap":       words("-p --max-retries"),
}

// Always inspect every word, including option values, regardless of the
// executable. Client-specific parsing only adds checks for short hosts.
func nonCanonicalIPv4(argv []string) bool {
	for _, token := range argv {
		if invalidAddressToken(strings.TrimSpace(token)) {
			return true
		}
	}

	verb := path.Base(argv[0])
	client := networkClients.has(verb)
	seenHost := false
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		if arg == outputRedirect {
			break
		}
		if verb == "curl" {
			option, value, attached := strings.Cut(arg, "=")
			if option == "--resolve" || option == "--connect-to" {
				if !attached && i+1 < len(argv) {
					i++
					value = argv[i]
				}
				if invalidCurlHosts(value) {
					return true
				}
				continue
			}
		}
		if clientValues[verb].has(arg) {
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		if seenHost && i == len(argv)-1 && decimal(arg) {
			switch verb {
			case "nc", "ncat", "telnet", "traceroute", "mtr":
				continue // trailing port or packet size
			}
		}
		host, _, colon := strings.Cut(arg, ":")
		if colon && !strings.Contains(host, "/") && (verb == "scp" || verb == "rsync") {
			if invalidHost(host) {
				return true
			}
			continue
		}
		if client || verb == "openssl" && argv[1] == "s_client" && argv[i-1] == "-connect" {
			if invalidHost(arg) {
				return true
			}
			seenHost = true
			if verb == "ssh" {
				break
			}
		}
	}
	return false
}

func invalidAddressToken(arg string) bool {
	if invalidCandidate(arg, false) {
		return true
	}
	if name, value, ok := strings.Cut(arg, "="); ok {
		hostOption := hostAssignment.MatchString(arg)
		if (hostOption || strings.HasPrefix(name, "-")) && invalidCandidate(value, hostOption) {
			return true
		}
	}
	if len(arg) > 2 && arg[0] == '-' && isASCIIAlpha(arg[1]) {
		// Both -xHOST and grouped switches such as -sxHOST.
		if invalidCandidate(arg[2:], false) {
			return true
		}
		i := 2
		for i < len(arg) && isASCIIAlpha(arg[i]) {
			i++
		}
		return i > 2 && invalidCandidate(arg[i:], false)
	}
	return false
}

func invalidCandidate(s string, explicitHost bool) bool {
	s = strings.TrimSpace(s)
	if scheme := schemePrefix.FindString(s); scheme != "" {
		s = s[len(scheme):]
		explicitHost = true
	}
	host := authorityHost(s)
	if !explicitHost && decimal(host) {
		return len(host) >= 7 || len(host) > 1 && host[0] == '0'
	}
	return invalidLiteral(host)
}

// curl --resolve uses host:port:address[,address...] and --connect-to
// uses host:port:host:port. Keep the port fields out of the address check.
func invalidCurlHosts(value string) bool {
	host, rest, _ := strings.Cut(value, ":")
	if invalidHost(strings.TrimPrefix(host, "+")) {
		return true
	}
	_, targets, _ := strings.Cut(rest, ":")
	for target := range strings.SplitSeq(targets, ",") {
		if invalidHost(target) {
			return true
		}
	}
	return false
}

// Cut before looking for userinfo so a dataset@snapshot in a path
// cannot supply a host. URL paths and query strings are data too.
func authorityHost(authority string) string {
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	return authority[strings.LastIndexByte(authority, '@')+1:]
}

func invalidHost(authority string) bool {
	return invalidLiteral(authorityHost(authority))
}

func invalidLiteral(host string) bool {
	if mappedIPv4.MatchString(host) {
		return true
	}
	if strings.Count(host, ":") == 1 {
		host, _, _ = strings.Cut(host, ":")
	}
	host = strings.TrimSuffix(host, ".")
	if !ipv4Literal.MatchString(host) {
		return false
	}
	ip, err := netip.ParseAddr(host)
	return err != nil || !ip.Is4()
}
