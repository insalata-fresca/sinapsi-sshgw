package approver

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
)

const (
	// callTimeout covers one whole call. It ends before the gateway stops
	// waiting for Open and Finish.
	callTimeout = 10 * time.Second

	MinTokenBytes = 16
	MaxTokenBytes = 4 << 10
)

var (
	// ErrUseRefused is a definite no to Use: this call did not claim the step.
	ErrUseRefused = errors.New("approval refused")
	// ErrCarriesToken and ErrBodyTooLarge stop a request before it is sent.
	ErrCarriesToken = errors.New("a command contains the approver token")
	ErrBodyTooLarge = errors.New("request body too large")
)

// refusals are the documented errors with their status. Only those with use set
// can answer Use. Any other answer leaves open whether the step was claimed.
var refusals = map[Refusal]struct {
	status int
	use    bool
}{
	"invalid_request":        {400, true},
	"unsupported_action":     {400, false},
	"unauthorized":           {401, true},
	Denied:                   {403, true},
	NotFound:                 {404, true},
	"receipt_not_found":      {404, false},
	"route_not_found":        {404, true},
	"method_not_allowed":     {405, true},
	"duplicate_proposal":     {409, false},
	Pending:                  {409, true},
	"approval_mismatch":      {409, true},
	StepUsed:                 {409, true},
	StepBlocked:              {409, true},
	"finish_conflict":        {409, false},
	Expired:                  {410, true},
	"body_too_large":         {413, true},
	"unsupported_media_type": {415, true},
	"digest_mismatch":        {422, false},
	TooManyOpen:              {429, false},
}

// HTTPStatus returns the contract status, or zero for an undocumented error.
func (r Refusal) HTTPStatus() int { return refusals[r].status }

// HTTP is the client side of spec/approver-http-v2.md. It sends every request
// once, on its own connection, and never repeats or redirects it. The caller
// compares the values in an answer with what it asked for.
type HTTP struct {
	base   string
	token  string
	client *http.Client
}

// NewHTTP reads the token once, from a file. Its errors show neither the token
// nor the URL.
func NewHTTP(base, tokenFile string) (*HTTP, error) {
	var problems []error
	if !ValidURL(base) || strings.ContainsAny(base, "?#") {
		problems = append(problems, errors.New("SSHGW_APPROVER_URL must be an HTTPS URL, or HTTP with a literal loopback address, without user, query or fragment"))
	}
	token, err := ReadToken(tokenFile)
	if err != nil {
		problems = append(problems, err)
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &HTTP{
		base: strings.TrimRight(base, "/"), token: token,
		client: &http.Client{
			Timeout:       callTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			// No proxy from the environment: it is not part of the settings. A
			// new connection for each call leaves nothing that Go would retry.
			Transport: &http.Transport{
				DisableKeepAlives: true, DisableCompression: true, Protocols: protocols,
				MaxResponseHeaderBytes: 16 << 10,
			},
		},
	}, nil
}

// ReadToken loads a gateway bearer from a regular file.
func ReadToken(path string) (string, error) {
	unreadable := errors.New("cannot read SSHGW_APPROVER_TOKEN_FILE")
	// A pipe would block the start.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", unreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return "", unreadable
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, MaxTokenBytes+3))
	if err != nil {
		return "", unreadable
	}
	token := TrimToken(raw)
	if !ValidToken(token) {
		return "", fmt.Errorf("SSHGW_APPROVER_TOKEN_FILE must hold one token of %d to %d printable ASCII characters without spaces or commas", MinTokenBytes, MaxTokenBytes)
	}
	return token, nil
}

// TrimToken removes the one line ending that a token file may have.
func TrimToken(raw []byte) string {
	return strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
}

// ValidToken reports whether a text can serve as a bearer token.
func ValidToken(token string) bool {
	return len(token) >= MinTokenBytes && len(token) <= MaxTokenBytes &&
		!strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' || r == ',' })
}

// CarriesToken reports whether a text contains the token.
func (h *HTTP) CarriesToken(text string) bool { return strings.Contains(text, h.token) }

func (h *HTTP) Open(ctx context.Context, p Proposal) (o Opened, err error) {
	for _, step := range p.Steps {
		if h.CarriesToken(step.Command) {
			return Opened{}, ErrCarriesToken
		}
	}
	err = h.call(ctx, OpenPath, p, http.StatusCreated, &o, "proposal_id", "request_digest", "approval_id", "approval_url?")
	return o, err
}

func (h *HTTP) Lookup(ctx context.Context, approvalID string, step int, caller string) (g Grant, err error) {
	err = h.call(ctx, LookupPath, LookupRequest{approvalID, step, caller}, http.StatusOK, &g,
		"approval_id", "step", "caller", "proposal_id", "request_digest", "step_digest", "valid_until")
	return g, err
}

func (h *HTTP) Use(ctx context.Context, g Grant, eventID string) (r Receipt, err error) {
	err = h.call(ctx, UsePath, UseRequest{g, eventID}, http.StatusOK, &r, "receipt_id", "approval_id", "step", "event_id")
	var refusal Refusal
	if errors.As(err, &refusal) && refusals[refusal].use {
		err = fmt.Errorf("%w: %w", ErrUseRefused, err)
	}
	return r, err
}

func (h *HTTP) Finish(ctx context.Context, r Receipt, o Outcome) error {
	return h.call(ctx, FinishPath, FinishRequest{r, o}, http.StatusNoContent, nil)
}

// call sends one request, accepts exactly one status and decodes the named
// members. It logs the cause of a failure, because the gateway only tells its
// caller that there was no usable answer.
func (h *HTTP) call(ctx context.Context, path string, in any, status int, out any, members ...string) error {
	err := h.exchange(ctx, path, in, status, out, members)
	if err != nil {
		log.Printf("approver %s: %q", path, err)
	}
	return err
}

func (h *HTTP) exchange(ctx context.Context, path string, in any, status int, out any, members []string) error {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(in); err != nil {
		return errors.New("request cannot be encoded")
	}
	if body.Len() > MaxBodyBytes {
		return ErrBodyTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, &body)
	if err != nil {
		return errors.New("request cannot be built")
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+h.token)
	res, err := h.client.Do(req)
	if err != nil {
		return transportError(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, MaxBodyBytes+1))
	if err != nil {
		return transportError(err)
	}
	if len(raw) > MaxBodyBytes {
		return errors.New("answer too large")
	}
	if res.StatusCode != status {
		var e ErrorResponse
		if decodeAnswer(raw, &e, "error") {
			if known, ok := refusals[Refusal(e.Error)]; ok && known.status == res.StatusCode {
				return Refusal(e.Error)
			}
		}
		return fmt.Errorf("undocumented answer with status %d", res.StatusCode)
	}
	if out != nil && !decodeAnswer(raw, out, members...) {
		return errors.New("answer breaks the contract")
	}
	return nil
}

// transportError keeps the cause only where its text cannot repeat bytes of the
// answer, which could be the token.
func transportError(err error) error {
	var dial *net.OpError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), os.IsTimeout(err):
		return context.DeadlineExceeded
	case errors.As(err, &dial) && dial.Op == "dial":
		return dial
	case errors.As(err, &certificate):
		return certificate
	}
	return errors.New("no complete HTTP answer")
}

// decodeAnswer requires every named member exactly once and ignores others. A
// name that ends with a question mark is optional. encoding/json alone would accept other case, repeated and missing members.
func decodeAnswer(raw []byte, out any, members ...string) bool {
	if !utf8.Valid(raw) {
		return false
	}
	required := make(map[string]bool, len(members))
	for _, name := range members {
		name, optional := strings.CutSuffix(name, "?")
		required[name] = !optional
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	fields := make(map[string]json.RawMessage, len(required))
	for d.More() {
		token, err := d.Token()
		name, ok := token.(string)
		var value json.RawMessage
		if err != nil || !ok || d.Decode(&value) != nil {
			return false
		}
		if _, wanted := required[name]; !wanted {
			continue
		}
		if fields[name] != nil || string(value) == "null" || value[0] == '"' && !jsontext.ValidString(value) {
			return false
		}
		fields[name] = value
	}
	if _, err := d.Token(); err != nil {
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		return false
	}
	for name, needed := range required {
		if needed && fields[name] == nil {
			return false
		}
	}
	exact, err := json.Marshal(fields)
	return err == nil && json.Unmarshal(exact, out) == nil
}
