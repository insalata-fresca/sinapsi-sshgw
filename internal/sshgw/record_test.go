package sshgw

import (
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
)

// A refusal by the file policy isn't a comparison of cores.
func TestFileRefusalQuestion(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"}]`))
	if err != nil {
		t.Fatal(err)
	}
	var events []DecisionEvent
	tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, func(e DecisionEvent) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}
	callTool(t, tools, "read_file", `{"connectionName":"default","remotePath":"/etc/shadow"}`)
	if len(events) != 1 {
		t.Fatal(events)
	}
	data := events[0].data()
	if data["question"] != "file-safety" {
		t.Fatalf("one core refused by policy, the event says %v with code %v", data["question"], data["code"])
	}
}

// A server that can't write has no write to audit. v0.3.1 kept an ordinary
// refusal on such a server as one decision event.
func TestReadRefusalIsNoWriteRecord(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writeDenyTokens":["other"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &Publisher{queue: make(chan brokerEvent, 4)}
	tools.SetWritePublisher(p)
	callTool(t, tools, "execute-command", `{"cmd":"cat /etc/shadow"}`)
	if len(p.queue) != 0 {
		t.Fatal("write audit for a refused read on a server without writes")
	}
}

func TestUploadRefusalQuestion(t *testing.T) {
	tools, _, _ := uploadFixture(t, nil)
	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	callTool(t, tools, "upload", uploadArgs(object{"remotePath": "/tmp/blocked.dat"}))
	if len(events) != 1 || events[0].data()["question"] != "upload-safety" {
		t.Fatal(events)
	}
}
