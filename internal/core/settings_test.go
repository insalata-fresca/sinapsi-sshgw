package core

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCoreSettings(t *testing.T) {
	s, err := parseSettings(nil)
	if err != nil || s.path != "" || s.compare || s.timeout != time.Second {
		t.Fatal(s, err)
	}
	for _, opt := range []string{"SSHGW_CORE=", "SSHGW_CORE=other", "SSHGW_CORE_PATH=/a", "SSHGW_CORE_SHA256=x", "SSHGW_CORE_TIMEOUT_MS=9", "SSHGW_CORE_TIMEOUT_MS=5001", "SSHGW_CORE_TIMEOUT_MS=1s", "SSHGW_CORE_COMPARE=yes", "SSHGW_CORE_COMPARE=true", "SSHGW_CORE_COMPARE=false", "SSHGW_CORE_OTHER=x", "SSHGW_CORES=external"} {
		key, _, _ := strings.Cut(opt, "=")
		if _, err := parseSettings([]string{opt}); err == nil || !strings.Contains(err.Error(), key) {
			t.Error(key)
		}
	}
	for _, value := range []string{"true", "false"} {
		if _, err := parseSettings([]string{"SSHGW_CORE=go", "SSHGW_CORE_COMPARE=" + value}); err == nil || !strings.Contains(err.Error(), "SSHGW_CORE_COMPARE") {
			t.Fatal("comparison requires external mode", value, err)
		}
	}
	for _, tc := range []struct{ path, sum, want string }{
		{"", "", "PATH"}, {"relative", "", "PATH"}, {"/a", "", "SHA256"}, {"/a", strings.Repeat("q", 64), "SHA256"}, {"/a", strings.Repeat("a", 63), "SHA256"},
	} {
		_, err := parseSettings([]string{"SSHGW_CORE=external", "SSHGW_CORE_PATH=" + tc.path, "SSHGW_CORE_SHA256=" + tc.sum})
		if err == nil || !strings.Contains(err.Error(), "SSHGW_CORE_"+tc.want) {
			t.Error(tc.want)
		}
	}
	for _, ms := range []string{"10", "5000"} {
		s, err := parseSettings([]string{"SSHGW_CORE=external", "SSHGW_CORE_PATH=/a", "SSHGW_CORE_SHA256=" + strings.Repeat("F0", 32), "SSHGW_CORE_COMPARE=true", "SSHGW_CORE_TIMEOUT_MS=" + ms})
		if err != nil || !s.compare || s.sum[0] != 240 || s.timeout.String() != map[string]string{"10": "10ms", "5000": "5s"}[ms] {
			t.Fatal(s, err)
		}
	}
}

func TestRestartBudget(t *testing.T) {
	var r retries
	now := time.Unix(0, 0)
	var history []time.Time
	for i := range 500 {
		delay := r.next(now)
		if i < 5 && delay != 100*time.Millisecond<<i {
			t.Fatalf("delay %d: %s", i, delay)
		}
		now = now.Add(delay)
		if i >= 5 && now.Sub(history[i-5]) < time.Minute {
			t.Fatal("more than five restarts in one minute")
		}
		history = append(history, now)
		r.starts = append(r.starts, now)
		if i >= 5 {
			r.delay = 0
		}
	}
}

func TestQueueDeadline(t *testing.T) {
	for _, tc := range []struct {
		name         string
		caller, wait time.Duration
		want         error
		busy         uint64
	}{
		{"caller", 50 * time.Millisecond, 50 * time.Millisecond, ErrRefused, 0},
		{"queue", 12 * time.Second, 10 * time.Second, ErrBusy, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := external{settings: settings{timeout: 20 * time.Millisecond}, jobs: make(chan job), down: make(chan struct{}), health: Health{Failures: make(map[string]uint64)}}
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), tc.caller)
			defer cancel()
			err := e.ask(ctx, []byte{1}, nil)
			elapsed := time.Since(start)
			if err != tc.want || elapsed < tc.wait || elapsed > tc.wait+time.Second {
				t.Fatal(err, elapsed)
			}
			data, err := json.Marshal(e.health)
			var h struct {
				Busy uint64 `json:"busy"`
			}
			if err != nil || json.Unmarshal(data, &h) != nil || h.Busy != tc.busy || len(e.health.Failures) != 0 || e.health.Restarts != 0 {
				t.Fatal(e.health)
			}
		})
	}
}

func TestCoreOperatorNotes(t *testing.T) {
	for name, phrases := range map[string][]string{
		"config.env.example": {"SSHGW_CORE_COMPARE=false", "exam cannot find every mistake"},
		"docs/upgrading.md":  {"SSHGW_CORE_COMPARE=false", "exam cannot find every mistake"},
		"README.md":          {"child in its own process group or session can survive", "decision core busy", "question_sha256", "SSHGW_CORE_COMPARE=false", "exam cannot find every mistake"},
	} {
		data, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			if !strings.Contains(string(data), phrase) {
				t.Errorf("missing %q in %s", phrase, name)
			}
		}
	}
}

func TestQueueCancellation(t *testing.T) {
	e := external{jobs: make(chan job), down: make(chan struct{}), health: Health{Failures: make(map[string]uint64)}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	timer := time.AfterFunc(20*time.Millisecond, cancel)
	defer timer.Stop()
	if err := e.ask(ctx, []byte{1}, nil); err != ErrRefused || e.health.Busy != 0 || len(e.health.Failures) != 0 || e.health.Restarts != 0 {
		t.Fatal("caller cancellation", err, e.health)
	}
}
