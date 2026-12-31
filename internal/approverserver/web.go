package approverserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed page.html
var pageHTML string

//go:embed style.css
var style []byte

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{
	"utc":   func(epoch int64) string { return time.Unix(epoch, 0).UTC().Format("02 Jan 2006 · 15:04:05 UTC") },
	"quote": strconv.QuoteToASCII,
}).Parse(pageHTML))

type page struct {
	Login        bool
	Inbox        []summary
	Review       *review
	CSRF, Logout string
}

const lifetime = 30 * time.Minute

type session struct {
	id    string
	until time.Time
}

// Bind the form to this session and exactly the review the operator saw.
func (sess session) csrf(id, digest string) string {
	mac := hmac.New(sha256.New, []byte(sess.id))
	mac.Write([]byte(id + "\x00" + digest))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) valid(id string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return id != "" && now.Before(s.current.until) && hmac.Equal([]byte(id), []byte(s.current.id))
}

func (s *Server) setSession(w http.ResponseWriter, sess session) {
	s.mu.Lock()
	s.current = sess
	s.mu.Unlock()
	age := int(lifetime.Seconds())
	if sess.id == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieName, Value: sess.id, Path: "/", HttpOnly: true,
		Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (s *Server) web(w http.ResponseWriter, r *http.Request) {
	if r.Host != s.host || r.URL.RawQuery != "" || r.URL.RawPath != "" {
		http.Error(w, "Invalid request", 400)
		return
	}
	if r.Method != "GET" && r.Method != "POST" {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", 405)
		return
	}
	if r.URL.Path == "/style.css" {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(style)
		return
	}
	id := ""
	if r.URL.Path != "/" {
		id = strings.TrimPrefix(r.URL.Path, "/approvals/")
		if raw, err := hex.DecodeString(id); err != nil || len(raw) != 32 || strings.ToLower(id) != id {
			http.NotFound(w, r)
			return
		}
	}
	var sess session
	if cookies := r.CookiesNamed(s.cookieName); len(cookies) == 1 {
		sess.id = cookies[0].Value
	}
	valid := s.valid(sess.id, s.ledger.now())
	if r.Method == "POST" {
		s.post(w, r, id, sess, valid)
		return
	}
	v := page{Login: !valid}
	if valid {
		v.Logout = sess.csrf("logout", "")
		var err error
		if id == "" {
			v.Inbox, err = s.ledger.inbox()
		} else {
			v.Review, err = s.ledger.review(id)
			if err == nil {
				v.CSRF = sess.csrf(id, v.Review.Digest)
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Ledger unavailable", 503)
			return
		}
	}
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, v); err != nil {
		http.Error(w, "Page unavailable", 500)
		return
	}
	// A no-referrer document makes browsers send Origin: null on form
	// POSTs. Preserve the origin locally without sending referrers off-site.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(buf.Bytes())
}

func exactForm(form url.Values, keys ...string) bool {
	if len(form) != len(keys) {
		return false
	}
	for _, key := range keys {
		if len(form[key]) != 1 {
			return false
		}
	}
	return true
}

func (s *Server) post(w http.ResponseWriter, r *http.Request, id string, sess session, valid bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || origins[0] != s.ledger.origin || len(r.Header.Values("Content-Type")) != 1 ||
		r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
		http.Error(w, "Request refused", 403)
		return
	}
	f := r.PostForm
	switch {
	case exactForm(f, "credential"):
		hash := sha256.Sum256([]byte(f.Get("credential")))
		if subtle.ConstantTimeCompare(hash[:], s.operator[:]) != 1 {
			http.Error(w, "Sign-in failed", 401)
			return
		}
		s.setSession(w, session{randomID(), s.ledger.now().Add(lifetime)})
	case !valid:
		http.Error(w, "Sign in again", 401)
		return
	case exactForm(f, "logout") && hmac.Equal([]byte(f.Get("logout")), []byte(sess.csrf("logout", ""))):
		s.setSession(w, session{})
	case id != "" && exactForm(f, "csrf", "digest", "decision") &&
		hmac.Equal([]byte(f.Get("csrf")), []byte(sess.csrf(id, f.Get("digest")))) &&
		(f.Get("decision") == "approved" || f.Get("decision") == "denied"):
		err := s.decide(sess, id, f.Get("digest"), f.Get("decision"))
		if errors.Is(err, errStale) {
			http.Error(w, "Decision unavailable. Reload the request.", 409)
			return
		}
		if err != nil {
			http.Error(w, "Ledger unavailable", 503)
			return
		}
	default:
		http.Error(w, "Request refused", 403)
		return
	}
	http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
}
