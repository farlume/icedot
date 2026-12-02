// Package notify dispatches optional out-of-band push notifications (ntfy,
// Feishu/Lark, Discord/Slack, or generic JSON webhooks) when an assistant
// finishes a turn or scheduled task.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type Sender struct {
	URL    string
	Client *http.Client
}

func New(webhookURL string) *Sender {
	u := strings.TrimSpace(webhookURL)
	if u == "" {
		return nil
	}
	return &Sender{
		URL:    u,
		Client: &http.Client{Timeout: 8 * time.Second},
	}
}

// Send dispatches a push notification synchronously (callers typically invoke it in a goroutine).
func (s *Sender) Send(ctx context.Context, botID, botName, preview string) error {
	if s == nil || s.URL == "" {
		return nil
	}
	title := botName
	if title == "" {
		title = "Ice"
	}
	msg := strings.TrimSpace(preview)
	if msg == "" {
		msg = "任务已完成"
	}
	if runes := []rune(msg); len(runes) > 300 {
		msg = string(runes[:300]) + "…"
	}

	low := strings.ToLower(s.URL)
	var (
		body        []byte
		contentType = "application/json; charset=utf-8"
		extraTitle  string
	)
	switch {
	case strings.Contains(low, "ntfy.") || strings.Contains(low, "/ntfy/"):
		body = []byte(msg)
		contentType = "text/plain; charset=utf-8"
		extraTitle = title
	case strings.Contains(low, "open.feishu.cn") || strings.Contains(low, "open.larksuite.com"):
		body, _ = json.Marshal(map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": "【" + title + "】\n" + msg},
		})
	default:
		body, _ = json.Marshal(map[string]any{
			"title":    title,
			"message":  msg,
			"text":     title + ": " + msg,
			"content":  "**" + title + "**\n" + msg,
			"bot_id":   botID,
			"bot_name": title,
		})
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "icedot-server")
	if extraTitle != "" {
		req.Header.Set("Title", extraTitle)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
