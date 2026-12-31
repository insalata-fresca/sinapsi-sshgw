package sshgw

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"testing"
)

// Each place where a refusal can repeat the caller, from the tool call to the
// broker payload, the local journal and the log.
func TestEventPlaces(t *testing.T) {
	for _, mode := range []string{"normal", "different", "malformed", "other-table", "short", "stderr"} {
		for _, compare := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", mode, compare), func(t *testing.T) {
				var logs bytes.Buffer
				old := log.Writer()
				log.SetOutput(&logs)
				defer log.SetOutput(old)
				publisher := &Publisher{queue: make(chan brokerEvent, 16)}
				f := &fakeTransport{}
				tools := writeTools(t, f, publisher)
				tools.emit = publisher.Emit
				tools.decider = fixtureDecider(t, mode, compare, noHurry)
				cmd := "demo --password " + canary
				count := 1
				if mode == "normal" {
					cmd = "echo " + canary + " | tee /srv/other/note"
					count = 2
				}
				journal := captureJournal(t, func() {
					got, _ := callTool(t, tools, "execute-command", `{"cmdString":`+quote(cmd)+`}`)
					if got["ok"] != false || strings.Contains(fmt.Sprint(got), canary) {
						t.Fatal("unsafe reply")
					}
				})
				if len(f.calls) != 0 || len(publisher.queue) != count || (journal != "") != (count == 2) {
					t.Fatal("missing refusal records")
				}
				for range count {
					event := <-publisher.queue
					data, err := json.Marshal(event.envelope("demo", ""))
					if err != nil || strings.Contains(string(data)+logs.String()+journal, canary) {
						t.Fatal("unsafe record")
					}
					if _, ok := event.(writeEvent); ok {
						if !strings.Contains(journal, fmt.Sprintf("%x", sha256.Sum256([]byte(cmd)))) || strings.TrimSpace(journal) != string(data) {
							t.Fatal("journal mismatch")
						}
					}
				}
			})
		}
	}
}
