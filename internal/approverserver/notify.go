package approverserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	slackWebhook  = regexp.MustCompile(`^https://hooks\.slack\.com/services/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+$`)
	telegramToken = regexp.MustCompile(`^[1-9][0-9]*:[A-Za-z0-9_-]+$`)
)

type destination struct {
	name, endpoint string
	chatID         int64 // Telegram only
	queue          chan notice
}

// Read only explicitly configured private files. Never propagate a path,
// credential, or URL parser error into startup logs.
func notificationValue(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
}

func readDestinations(cfg Config, secure bool, machine, operator string) ([]destination, error) {
	if cfg.SlackWebhookFile == "" && cfg.TelegramTokenFile == "" && cfg.TelegramChatIDFile == "" {
		return nil, nil
	}
	containsCredential := func(s string) bool {
		return strings.Contains(s, machine) || strings.Contains(s, operator)
	}
	if !secure || containsCredential(cfg.Origin) {
		return nil, errors.New("notifications require a credential-free HTTPS review origin")
	}
	var destinations []destination
	if cfg.SlackWebhookFile != "" {
		hook := notificationValue(cfg.SlackWebhookFile)
		if !slackWebhook.MatchString(hook) || containsCredential(hook) {
			return nil, errors.New("provide a private Slack incoming webhook file for hooks.slack.com")
		}
		destinations = append(destinations, destination{name: "Slack", endpoint: hook})
	}
	if cfg.TelegramTokenFile != "" || cfg.TelegramChatIDFile != "" {
		token := notificationValue(cfg.TelegramTokenFile)
		chat := notificationValue(cfg.TelegramChatIDFile)
		id, err := strconv.ParseInt(chat, 10, 64)
		if !telegramToken.MatchString(token) || containsCredential(token) || containsCredential(chat) ||
			err != nil || id == 0 || strconv.FormatInt(id, 10) != chat {
			return nil, errors.New("provide private Telegram bot token and numeric chat ID files")
		}
		destinations = append(destinations, destination{name: "Telegram", endpoint: "https://api.telegram.org/bot" + token + "/sendMessage", chatID: id})
	}
	return destinations, nil
}

// Only the review link and the delivery deadline cross the commit
// boundary. There is no proposal body, browser session or machine token here.
type notice struct {
	link   string
	expiry time.Time
}

type notifications struct {
	client       *http.Client
	destinations []destination
	cancel       context.CancelFunc
	workers      sync.WaitGroup
}

func notificationClient() *http.Client {
	return &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		// One connection per POST. No environment proxy, retries or redirects.
		Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16 << 10},
	}
}

func startNotifications(destinations []destination, now func() time.Time) *notifications {
	ctx, cancel := context.WithCancel(context.Background())
	n := &notifications{cancel: cancel, destinations: destinations, client: notificationClient()}
	for i := range destinations {
		d := &destinations[i]
		d.queue = make(chan notice, 32)
		n.workers.Add(1)
		go func() {
			defer n.workers.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case msg := <-d.queue:
					if ctx.Err() != nil {
						return
					}
					if now().Before(msg.expiry) && !d.send(ctx, n.client, msg) {
						// Both providers put credentials in the request URL.
						log.Printf("%s review notification failed", d.name)
					}
				}
			}
		}()
	}
	return n
}

// Never make Open wait for a provider or for space in its queue.
func (n *notifications) enqueue(link string, expiry int64) {
	msg := notice{link, time.Unix(expiry, 0)}
	for _, d := range n.destinations {
		select {
		case d.queue <- msg:
		default:
			log.Printf("%s review notification queue full", d.name)
		}
	}
}

func (d *destination) send(parent context.Context, client *http.Client, msg notice) bool {
	ctx, cancel := context.WithDeadline(parent, msg.expiry)
	defer cancel()
	payload := map[string]any{"text": "A request is awaiting review.\n" + msg.link}
	if d.chatID != 0 {
		payload["chat_id"] = d.chatID
		payload["link_preview_options"] = map[string]bool{"is_disabled": true}
	} else {
		payload["unfurl_links"] = false
		payload["unfurl_media"] = false
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil || ctx.Err() != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	reply := io.LimitReader(res.Body, 64<<10)
	if d.chatID != 0 {
		var result struct {
			OK bool `json:"ok"`
		}
		return json.NewDecoder(reply).Decode(&result) == nil && result.OK
	}
	b, err := io.ReadAll(reply)
	return err == nil && strings.TrimSpace(string(b)) == "ok"
}
