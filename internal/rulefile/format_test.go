package rulefile

import (
	"fmt"
	"strings"
	"testing"
)

const toolHeader = "tool demo\nsource manual\ntrial none: example\n"
const demoRow = "row demo : leaf 0-0\npass demo\nrefuse demo -z\n"

func expectProblem(t *testing.T, data, reason string) {
	t.Helper()
	_, err := Read(sourceFile(t, data))
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Errorf("want %q, got %v for %q", reason, err, data)
	}
}

func TestLiteralPositions(t *testing.T) {
	for _, line := range []string{
		"policy globalAllowOverride %s", "verbdirs %s", "row demo %s : leaf 0-0",
		"also demo %s", "opt -a none needs(%s)", "opt -a either pattern(some(chars(%s)))",
		"opt -a either word(%s)", "words more %s", "opt -a either list(%s a)",
		"opt -a either pattern(once(chars(%s)))",
	} {
		for _, token := range []string{"@fields", "a-z", "A-Z", "0-9", "#note", "#"} {
			reason := "quote literal " + token
			if token == "@fields" && (strings.HasPrefix(line, "words ") || strings.Contains(line, "word(")) {
				reason = "undefined list fields"
			}
			expectProblem(t, toolHeader+demoRow+fmt.Sprintf(line, token)+"\n", reason)
			if reason != "undefined list fields" {
				expectProblem(t, "words fields a\n"+toolHeader+demoRow+fmt.Sprintf(line, token)+"\n", reason)
			}
		}
	}
	for _, line := range []string{"opt -a either list(, %s)", "opt -a either pattern(once(%s))"} {
		expectProblem(t, toolHeader+demoRow+fmt.Sprintf(line, "@unknown")+"\n", "undefined list unknown")
		expectProblem(t, toolHeader+demoRow+fmt.Sprintf(line, "#note")+"\n", "quote literal #note")
	}
	data := "# café\nwords fields \"@fields\" \"a-z\" \"A-Z\" \"0-9\" \"#note\" @\n" +
		toolHeader + demoRow + "opt -a either word(@fields)\nopt -b either list(, a-z A-Z 0-9 @fields)\n" +
		"opt -c either pattern(once(a-z A-Z 0-9 @fields))\nopt -d either text # café\n"
	r, err := Read(sourceFile(t, data))
	if err != nil {
		t.Fatal(err)
	}
	opts := r.Table.Nodes[0].Options
	if strings.Join(opts[0].Arg.Words, " ") != "@fields a-z A-Z 0-9 #note @" {
		t.Fatal("quoted literals")
	}
	for _, opt := range opts[1:3] {
		if p := opt.Arg.Parts[0]; p.Class != 7 || len(p.Words) != 6 {
			t.Errorf("expansion: %+v", p)
		}
	}
}

func TestSourceText(t *testing.T) {
	for _, line := range []string{"# note", "source note", "trial note", "opt -a either text # note", "refuse demo"} {
		for _, s := range []string{"\x00", "\r", "\t", "\x7f", "\u009f", "\u061c", "\u200e", "\u200f",
			"\u2028", "\u2029", "\u202a", "\u202b", "\u202c", "\u202d", "\u202e",
			"\u2066", "\u2067", "\u2068", "\u2069", "\xff"} {
			expectProblem(t, toolHeader+demoRow+line+s+"x\n", "invalid text")
		}
	}
	expectProblem(t, toolHeader+demoRow+"opt -a either word(\"\\u2028\")\n", "non-printable token")
	for _, data := range []string{"", "# note", toolHeader + strings.TrimSuffix(demoRow, "\n")} {
		expectProblem(t, data, "missing final line feed")
	}
	if _, err := Read(sourceFile(t, "policy protected /a"), sourceFile(t, "# tail\n")); err == nil {
		t.Fatal("accepted incomplete first file")
	}
}

func TestRuleChecks(t *testing.T) {
	base := toolHeader + demoRow
	expectProblem(t, "block common\nend\n"+toolHeader+"row demo : leaf 0-0 literal\nuse common\npass demo\nrefuse demo x\n", "literal excludes use")
	if _, err := Read(sourceFile(t, toolHeader+"row demo : leaf 1-1 literal\nslot text # display\npass demo --x\nrefuse demo\n")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ data, reason string }{
		{base + "policy protected demo/**\n", "protected glob"},
		{base + "policy protected \"?demo\"\n", "protected glob"},
		{base + "policy globalDeny copies \"\"\n", "copies needs"},
		{base + "policy globalDeny copies **/x.*\n", "copies needs"},
		{base + "policy protected copies /srv/x/\n", "copies needs"},
		{base + "policy protected copies\n", "missing pattern"},
		{base + "policy protected \"copies\" /srv/x\n", "protected glob"},
		{base + "refuse ;\n", "printable command"},
		{base + "pass   & | ; \n", "printable command"},
		{base + "refuse   \n", "printable command"},
		{base + "trial none\n", "trial needs"},
		{base + "trial none reason\n", "trial needs"},
		{base + "trial none, reason\n", "trial needs"},
		{base + "trial none.\n", "trial needs"},
		{base + "trial none : reason\n", "trial needs"},
		{base + "refuse demo -z # note\n", "invalid refuse: SPLIT_ERROR"},
		{base + "refuse demo ;\n", "invalid refuse: NO_STAGE"},
		{base + "refuse demo " + strings.Repeat("x ", 256) + "\n", "invalid refuse: TOO_MANY_WORDS"},
		{base + "refuse demo " + strings.Repeat("x=", 15) + strings.Repeat("x", 3000) + "\n", "invalid refuse: TOO_MUCH_TEXT"},
		{base + "trial none:   \n", "trial needs"},
		{base + "words fields a\nwords fields @fields\n", "unused fields"},
		{base + "words fields a\n", "unused fields"},
		{base + "block example\nopt -a none\nend\n", "unused example"},
		{base + "opt -a either host\n", "host or url needs sends"},
		{base + "row demo sub : leaf 0-0\npass demo sub\nrefuse demo -z\n", "unreachable demo sub"},
		{base + "also missing sub\n", "unreachable missing sub"},
		{base + "also demo\n", "duplicate path demo"},
		{base + "refuse missing\n", "invalid refuse: UNKNOWN_VERB"},
		{toolHeader + "row demo : leaf 0-0 effect=3\nrefuse demo -z\n", "need a refuse with FORBIDDEN_EFFECT"},
		{toolHeader + "row demo : leaf 0-0 effect=3\nrefuse demo\ntool other\nsource manual\ntrial none: example\nrow other : leaf 0-0 effect=3\nrefuse demo\n", "need a refuse with FORBIDDEN_EFFECT"},
	} {
		expectProblem(t, tc.data, tc.reason)
	}
	if _, err := Read(sourceFile(t, toolHeader+"row demo : leaf 0-0 effect=3\nalso other\nrefuse other\n")); err != nil {
		t.Fatal(err)
	}
}

func TestListAcrossFiles(t *testing.T) {
	head := sourceFile(t, "words fields a\n")
	tail := sourceFile(t, "words fields b\n"+toolHeader+demoRow+"opt -f either word(@fields)\npass demo -fa\npass demo -fb\n")
	if _, err := Read(head, tail); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"word(@fields)", "list(, @fields)", "pattern(once(@fields))"} {
		if _, err := Read(head, sourceFile(t, toolHeader+demoRow+"opt -f either "+arg+"\npass demo -fa\n")); err != nil {
			t.Fatal(err)
		}
	}
}
