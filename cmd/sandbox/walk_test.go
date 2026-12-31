//go:build linux

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The automated mode must never pass without an approved run. Only a person
// can deny a request or let it expire without failing the walkthrough.
func TestAwaitDecision(t *testing.T) {
	for _, tc := range []struct {
		name, answer  string
		test          bool
		granted, fail bool
	}{
		{"test approved", `{"ok":false,"code":"approval_mismatch"}`, true, true, false},
		{"test denied", `{"ok":false,"code":"approval_denied"}`, true, false, true},
		{"test expired", `{"ok":false,"code":"approval_expired"}`, true, false, true},
		{"test pending", `{"ok":false,"code":"approval_pending"}`, true, false, true},
		{"test ran another command", `{"ok":true}`, true, false, true},
		{"person approved", `{"ok":false,"code":"approval_mismatch"}`, false, true, false},
		{"person denied", `{"ok":false,"code":"approval_denied"}`, false, false, false},
		{"person let it expire", `{"ok":false,"code":"approval_expired"}`, false, false, false},
		{"person, other command ran", `{"ok":true}`, false, false, true},
		{"person, unknown answer", `{"ok":false,"code":"step_used"}`, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":%q}]}}`, tc.answer)
			}))
			defer gateway.Close()
			s := &sandbox{test: tc.test, mcpURL: gateway.URL, http: gateway.Client()}
			granted, err := s.awaitDecision(t.Context(), strings.Repeat("a", 64))
			if granted != tc.granted || (err != nil) != tc.fail {
				t.Fatalf("granted=%t err=%v", granted, err)
			}
		})
	}
}
