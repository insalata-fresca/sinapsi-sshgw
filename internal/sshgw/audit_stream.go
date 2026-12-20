package sshgw

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
)

const writeSubject = "sinapsi.audit.sshgw.write."

// Discovery and publishing use the same scoped identity as Q2. No stream
// creation or configuration changes are attempted by the gateway.
type auditStream interface {
	discover(context.Context) (string, error)
	publish(context.Context, string, string, []byte) (*nats.PubAck, error)
}

type streamConnection struct {
	*nats.Conn
	js nats.JetStreamContext
}

func (c *streamConnection) discover(ctx context.Context) (string, error) {
	name, err := c.js.StreamNameBySubject(writeSubject+">", nats.Context(ctx))
	if err != nil {
		return "", err
	}
	info, err := c.js.StreamInfo(name, nats.Context(ctx))
	if err != nil {
		return "", err
	}
	if info != nil && !info.Config.NoAck {
		for _, pattern := range info.Config.Subjects {
			if coversWrites(pattern) {
				return name, nil
			}
		}
	}
	return "", errors.New("no acknowledged stream covers all write subjects")
}

// A partial intersection or a literal single-server binding is insufficient.
func coversWrites(pattern string) bool {
	prefix := strings.Split(strings.TrimSuffix(writeSubject, "."), ".")
	for i, token := range strings.Split(pattern, ".") {
		if token == ">" {
			return i <= len(prefix)
		}
		if i >= len(prefix) || (token != "*" && token != prefix[i]) {
			return false
		}
	}
	return false
}

func (c *streamConnection) publish(ctx context.Context, stream, subject string, data []byte) (*nats.PubAck, error) {
	return c.js.Publish(subject, data, nats.Context(ctx), nats.ExpectStream(stream))
}

func publishAudit(ctx context.Context, nc eventConnection, stream, subject string, data []byte) bool {
	js, ok := nc.(auditStream)
	if !ok || stream == "" {
		return false
	}
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ack, err := js.publish(wait, stream, subject, data)
	return err == nil && ack != nil && ack.Stream == stream && ack.Sequence > 0 && !ack.Duplicate
}
