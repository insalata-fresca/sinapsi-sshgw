package corev3

// Test-only access for the external test that reads the public table.
var TextLoadForTest = textLoad
var MatchForTest = pattern
var RaceEnabledForTest bool

func FixedForTest(s string) string { return plan(s).fixed }

func HiddenForTest(p Policy) func(string) bool {
	x := paths{Policy: p}
	return x.hiddenFolded
}
