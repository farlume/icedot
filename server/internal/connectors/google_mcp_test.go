package connectors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServeGoogleMCPToolsAndCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gtok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/gmail/v1/users/me/messages"):
			_, _ = w.Write([]byte(`{"messages":[{"id":"m1"}]}`))
		case strings.HasPrefix(r.URL.Path, "/calendar/v3/calendars/primary/events"):
			_, _ = w.Write([]byte(`{"items":[{"summary":"Standup"}]}`))
		case strings.HasPrefix(r.URL.Path, "/drive/v3/files"):
			_, _ = w.Write([]byte(`{"files":[{"id":"f1","name":"Roadmap"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	GoogleAPIBase = srv.URL
	defer func() { GoogleAPIBase = "" }()

	// tools/list
	out, err := ServeGoogleMCP(context.Background(), srv.Client(), "gtok", []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "gmail_send") || !strings.Contains(string(out), "calendar_list_events") || !strings.Contains(string(out), "drive_search") {
		t.Fatalf("missing expected google tools: %s", out)
	}

	// tools/call gmail_search
	callBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params":  map[string]any{"name": "gmail_search", "arguments": map[string]any{"query": "is:unread"}},
	})
	callOut, err := ServeGoogleMCP(context.Background(), srv.Client(), "gtok", callBody)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(callOut), "m1") {
		t.Fatalf("unexpected gmail_search output: %s", callOut)
	}
}
