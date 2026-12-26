package corev3

import (
	"reflect"
	"strings"
	"testing"
)

func TestLexExamples(t *testing.T) {
	for _, tc := range []struct {
		s    string
		code byte
		want [][]string
	}{
		{`a "\\" b`, 0, [][]string{{"a", "\\", "b"}}},
		{`a"\q"`, 0, [][]string{{"a\\q"}}},
		{`a"\$"`, 2, nil}, {`a"\""`, 1, nil},
		{`a"b"c '' d`, 0, [][]string{{"abc", "", "d"}}},
		{`""#`, 0, [][]string{{"#"}}}, {"#a", 7, nil}, {"a#b", 0, [][]string{{"a#b"}}},
		{"cat f 2>/dev/null | wc", 0, [][]string{{"cat", "f"}, {"wc"}}},
		{"a >\t/dev/null", 0, [][]string{{"a"}}}, {"a >>/dev/null|b", 0, [][]string{{"a"}, {"b"}}},
		{"a >&2", 0, [][]string{{"a"}}}, {"a &>/dev/null", 0, [][]string{{"a"}}},
		{"a &>/dev/null|b", 0, [][]string{{"a"}, {"b"}}},
		{`"2">/dev/null`, 6, nil},
		{"a &>&1", 3, nil}, {"a x>/dev/null", 6, nil}, {`"a">/dev/null`, 6, nil},
		{"a 1>2", 6, nil}, {"a >/dev/null;", 6, nil}, {"a||b", 5, nil}, {"| a", 5, nil}, {"a |", 10, nil},
		{"ls * ;", 4, nil}, {"ls *|", 10, nil}, {"ls ~", 11, nil}, {"a=~", 11, nil}, {"'x'~", 0, [][]string{{"x~"}}},
		{"ls \xff\xfe", 0, [][]string{{"ls", "\xff\xfe"}}}, {"a\x00b", 0, [][]string{{"a\x00b"}}},
		{"", 0, nil}, {"2>/dev/null", 0, nil}, {"(", 8, nil}, {"'", 9, nil},
	} {
		got, c := Lex(tc.s)
		if c != tc.code || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %q %d", tc.s, got, c)
		}
	}
}
func TestWords(t *testing.T) {
	for _, tc := range []struct {
		s    string
		code byte
	}{
		{"\xff", InvalidUTF8}, {"\t\u0085", Blank}, {"\u200b", 0}, {"\u180e", 0}, {"a\t", ControlCharacter}, {"a\u009f", ControlCharacter}, {"'", SplitError}, {">/dev/null", NoStage},
		{strings.Repeat("a|", 15) + "a", 0}, {strings.Repeat("a|", 16) + "a", TooManyWords},
		{strings.Repeat("a ", 256), 0}, {strings.Repeat("a ", 257), TooManyWords},
		{strings.Repeat("a", 4096), 0}, {strings.Repeat("a", 4097), TooManyWords},
	} {
		_, code, _ := Words(tc.s)
		if code != tc.code {
			t.Errorf("len %d: %d, want %d", len(tc.s), code, tc.code)
		}
	}
}
