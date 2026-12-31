package approvertest

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Browser uses only the public login and review forms, with its own cookie jar.
// The machine client never receives a session cookie.
type Browser struct {
	Client *http.Client
	Origin string
}

func NewBrowser(origin string) *Browser {
	jar, _ := cookiejar.New(nil)
	return &Browser{Origin: origin, Client: &http.Client{Jar: jar, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *Browser) Page(t testing.TB, path string, form url.Values, want int) string {
	t.Helper()
	method := "GET"
	if form != nil {
		method = "POST"
	}
	req, err := http.NewRequest(method, b.Origin+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Origin", b.Origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := b.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s status=%d want=%d err=%v", method, path, res.StatusCode, want, err)
	}
	return string(data)
}

func DecisionForm(t testing.TB, html, decision string) url.Values {
	t.Helper()
	form := url.Values{"decision": {decision}}
	for _, name := range []string{"csrf", "digest"} {
		m := regexp.MustCompile(`name="` + name + `" value="([a-f0-9]{64})"`).FindStringSubmatch(html)
		if len(m) != 2 {
			t.Fatalf("missing %s in decision form", name)
		}
		form.Set(name, m[1])
	}
	return form
}
