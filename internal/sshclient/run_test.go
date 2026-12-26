package sshclient

import (
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"golang.org/x/crypto/ssh"
	"testing"
)

func TestRunOnWire(t *testing.T) {
	for _, dir := range []string{"", "/srv/demo", "/srv/demo's"} {
		const command = "echo 'a b' ; pwd && echo \"c\""
		entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, requests <-chan *ssh.Request) {
			req := <-requests
			var msg struct{ Command string }
			if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &msg) != nil || msg.Command != corev3.Run(dir, command) {
				t.Errorf("wrong exec: %q", msg.Command)
				return
			}
			req.Reply(true, nil)
			ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
		})
		if _, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, command, nil, dir); err != nil {
			t.Fatal(err)
		}
	}
}
