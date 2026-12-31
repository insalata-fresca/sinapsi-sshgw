package approver

import (
	"strings"
	"testing"
)

func TestValidURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://approver.example.test/a/1": true,
		"http://127.0.0.1:8080/a":           true,
		"http://[::1]/a":                    true,
		"http://192.0.2.7/a":                false,
		"http://localhost/a":                false,
		"https://user@example.test/a":       false,
		"https:///a":                        false,
		"javascript:alert(1)":               false,
		"/a":                                false,
		"":                                  false,
		"https://example.test/\n":           false,
		"https://example.test/" + strings.Repeat("a", 2048): false,
	} {
		if ValidURL(raw) != want {
			t.Errorf("%q: want %v", raw, want)
		}
	}
}
