package gate

type stringSet map[string]struct{}

func set(values ...string) stringSet {
	result := make(stringSet, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func (s stringSet) has(value string) bool {
	_, ok := s[value]
	return ok
}

type verbSpec struct {
	read, mutating, writeFlags stringSet
}

// These output flags can overwrite local files. Refuse them even in shadow.
var curlFileFlags = names(policy.CurlFileFlags)

// Based on CommandCapabilities at the legacy fixture, with Go hardening.
// Only explicitly reversible writes receive the reversible tier.
var reversibleVerbs = names(policy.ReversibleVerbs)

// Operator-designated init-script recovery commands retain their auto-approval.
var autoApprovedCommands = names(policy.AutoApprovedCommands)

var mutatingVerbs = names(policy.MutatingVerbs)

var reversibleSubcommands = sets(policy.ReversibleSubcommands)

var readVerbs = verbs(policy.ReadVerbs)
