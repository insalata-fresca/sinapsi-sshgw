package gate

import (
	"regexp"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

var policy = &rules.Default
var networkSchemes = rules.Names(policy.NetworkSchemes)
var protectedUploadRoots = rules.Names(policy.ProtectedUploadRoots)
var writeRoots = rules.Names(policy.WriteRoots)
var shallowWriteRoots = names(policy.ShallowWriteRoots)
var gitObjectFlags = names(policy.GitObjectFlags)
var gitDeleteFlags = names(policy.GitDeleteFlags)
var initScripts = names(policy.InitScripts)
var pruneKinds = names(policy.PruneKinds)
var removeFlags = names(policy.RemoveFlags)
var proxmoxTools = names(policy.ProxmoxTools)

// Bind the published sanitizer's lookup table to the embedded rules.
func init() { sensitiveKeys = names(policy.SensitiveKeys) }

// Treat every configured pattern component as a literal.
func literals(rows []rules.Row) string {
	parts := rules.Names(rows)
	for i, s := range parts {
		parts[i] = regexp.QuoteMeta(s)
	}
	return strings.Join(parts, "|")
}

func names(rows []rules.Row) stringSet {
	if rows == nil {
		return nil
	}
	return set(rules.Names(rows)...)
}

func convert[A, B any](src map[string]A, fn func(A) B) map[string]B {
	dst := make(map[string]B, len(src))
	for k, v := range src {
		dst[k] = fn(v)
	}
	return dst
}

func sets(src map[string][]rules.Row) map[string]stringSet { return convert(src, names) }
func nested(src map[string]map[string][]rules.Row) map[string]map[string]stringSet {
	return convert(src, sets)
}
func options(v rules.Options) optionSpec {
	return optionSpec{switches: names(v.Switches), values: names(v.Values)}
}
func optionTable(src map[string]rules.Options) map[string]optionSpec { return convert(src, options) }
func grammar(g rules.Grammar) optionGrammar {
	return optionGrammar{switches: g.Switches, values: g.Values, attached: g.Attached, long: names(g.Long), valued: names(g.Valued), negated: g.Negated}
}
func verbs(src map[string]rules.Verb) map[string]verbSpec {
	return convert(src, func(v rules.Verb) verbSpec {
		return verbSpec{read: names(v.Read), mutating: names(v.Mutating), writeFlags: names(v.WriteFlags)}
	})
}
func refused(r rules.Refusal) refusal {
	return refusal{short: r.Short, takesValue: r.TakesValue, long: names(r.Long), safe: names(r.Safe)}
}
func refusals(src map[string]rules.Refusal) map[string]refusal { return convert(src, refused) }

var gitHistoryRefusal = refused(policy.GitHistoryRefusal)
var gitStatusRefusal = refused(policy.GitStatusRefusal)
var zpoolRefusal = refused(policy.ZpoolRefusal)
