package sshgw

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

func TestCSharpHTTPContract(t *testing.T) {
	var fixture struct {
		Registry json.RawMessage
		Cases    []struct {
			Name, Mode, Request string
			Headers             map[string]string
			Status              int
			Response            json.RawMessage
		}
	}
	loadFixture(t, "testdata/contract.json", &fixture)
	reg, err := registry.ParseJSON(fixture.Registry)
	if err != nil {
		t.Fatal(err)
	}
	client, err := sshclient.New(config.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	// Keep the C# captures intact. These cases exercise the intentional
	// stricter rule on ambiguous requests, with an explicit Go expectation.
	differences := map[string]bool{
		"case-sensitive-params": true, "case-sensitive": true, "case-sensitive-alias": true,
		"duplicate-arguments": true, "duplicate": true,
		"duplicate-invalid-first": true, "duplicate-invalid-last": true,
	}
	var stricter, uploadCases int
	for _, c := range fixture.Cases {
		t.Run(c.Mode+"/"+c.Name, func(t *testing.T) {
			tools, err := NewTools(reg, client, config.Defaults(), c.Mode == "shadow", nil)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(c.Request))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/json, text/event-stream")
			for k, v := range c.Headers {
				request.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			Handler(tools).ServeHTTP(w, request)
			// Only the upload contract changed. Compare all other captured
			// tools verbatim and check the new schema independently.
			if c.Name == "tools-list" || c.Name == "forwarded-session" {
				uploadCases++
				var expected struct {
					JSONRPC string `json:"jsonrpc"`
					ID      int    `json:"id"`
					Result  struct {
						Tools []object `json:"tools"`
					} `json:"result"`
				}
				if err := json.Unmarshal(c.Response, &expected); err != nil {
					t.Fatal(err)
				}
				for i, tool := range expected.Result.Tools {
					if tool["name"] == "upload" {
						expected.Result.Tools[i] = catalog(false, false)[0]
					}
				}
				c.Response, err = json.Marshal(expected)
				if err != nil {
					t.Fatal(err)
				}
			}
			switch {
			case strings.HasPrefix(c.Name, "upload-"):
				uploadCases++
				if w.Code != http.StatusOK {
					t.Fatalf("upload status %d", w.Code)
				}
				assertJSONEqual(t, w.Body.Bytes(), []byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"An error occurred invoking 'upload'."}],"isError":true}}`))
				return
			case c.Name == "case-sensitive-method":
				stricter++
				if w.Code != http.StatusBadRequest {
					t.Fatalf("case-variant method returned %d", w.Code)
				}
				assertJSONEqual(t, w.Body.Bytes(), []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"invalid JSON-RPC message"}}`))
				return
			case differences[c.Name]:
				stricter++
				if w.Code != http.StatusOK {
					t.Fatalf("ambiguous parameters returned %d", w.Code)
				}
				assertJSONEqual(t, w.Body.Bytes(), []byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32603,"message":"An error occurred."}}`))
				return
			}
			if w.Code != c.Status {
				t.Fatalf("status = %d, want %d: %s", w.Code, c.Status, w.Body)
			}
			if w.Body.Len() == 0 && bytes.Equal(c.Response, []byte("null")) {
				return
			}
			assertJSONEqual(t, w.Body.Bytes(), c.Response)
		})
	}
	if stricter != 16 {
		t.Fatalf("tested %d intentional differences, want 16", stricter)
	}
	t.Logf("%d C# HTTP matches, %d stricter refusals, %d revised upload cases", len(fixture.Cases)-stricter-uploadCases, stricter, uploadCases)
}

func loadFixture(t *testing.T, path string, dst any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatal(err)
	}
}

func assertJSONEqual(t *testing.T, got, want []byte) {
	t.Helper()
	var actual, expected any
	if json.Unmarshal(got, &actual) != nil || json.Unmarshal(want, &expected) != nil ||
		!reflect.DeepEqual(actual, expected) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
