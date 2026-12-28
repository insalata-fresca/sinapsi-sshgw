package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestExamples(t *testing.T) {
	rows, err := os.ReadFile("testdata/examples.txt")
	if err != nil {
		t.Fatal(err)
	}
	codes := strings.Fields(`UNDERSTOOD UNKNOWN_VERB VERB_DIRECTORY UNKNOWN_SUBCOMMAND MISSING_SUBCOMMAND
 UNKNOWN_OPTION UNEXPECTED_VALUE MISSING_VALUE VALUE_FORM OPTION_LIKE_VALUE REPEATED_OPTION
 DASHDASH_REFUSED OPTION_AFTER_OPERAND BAD_ARGUMENT TOO_FEW_OPERANDS TOO_MANY_OPERANDS
 CANDIDATE_LIMIT FORBIDDEN_EFFECT SELECTOR_MISSING SENDS_AFTER_PIPE FOLLOWS_LINKS NO_TARGET`)
	integer := func(s string) int {
		if s == "-" {
			return 65535
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for row := range strings.Lines(string(rows)) {
		t.Run(strings.TrimSpace(row), func(t *testing.T) {
			fields := strings.Split(row, "|")
			for i := range fields {
				fields[i] = strings.TrimSpace(fields[i])
			}
			q := demo()
			if len(fields) == 8 {
				change := fields[0]
				fields = fields[1:]
				switch change {
				case "verbdirs=/":
					q.dirs = []string{"/"}
				case "remove verbdirs /demo/bin":
					q.dirs = nil
				case "remove demo --alpha-two", "remove demo -n":
					q.nodes[0].options = slices.DeleteFunc(q.nodes[0].options, func(o option) bool { return o.name == strings.Fields(change)[2] })
				case "remove tool/show", "remove tool":
					q.nodes = slices.DeleteFunc(q.nodes, func(n node) bool { return strings.Join(n.path, "/") == strings.Fields(change)[1] })
				default:
					t.Fatal(change)
				}
			}
			if fields[0] == "1" {
				q.stages = [][]string{{"demo"}}
			}
			s := strings.ReplaceAll(fields[1], "@{64}", strings.Repeat("@", 64))
			words := strings.Fields(strings.ReplaceAll(s, "@{65}", strings.Repeat("@", 65)))
			for i, w := range words {
				if w == "\"\"" {
					words[i] = ""
				}
			}
			want := entry{class: byte(integer(fields[2])), code: byte(slices.Index(codes, fields[3])), word: integer(fields[5])}
			if fields[4] != "0" {
				want.detail = fields[4][1]
			}
			switch fields[6] {
			case "-":
			case "1:8 to 1:71":
				for k := 8; k <= 71; k++ {
					want.paths = append(want.paths, candidate{1, k, 0})
				}
			default:
				for _, s := range strings.Fields(fields[6]) {
					var p candidate
					if _, err := fmt.Sscanf(s, "%d:%d", &p.word, &p.offset); err != nil {
						t.Fatal(err)
					}
					if strings.HasSuffix(s, "r") {
						p.flags = 1
					}
					want.paths = append(want.paths, p)
				}
			}
			q.check(t, words, want)
		})
	}
}
