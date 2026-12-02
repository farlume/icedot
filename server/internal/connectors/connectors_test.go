package connectors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeMCPJSONAndSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sess_42")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05"}}`))
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "sess_42" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[{\"name\":\"search_docs\"},{\"name\":\"read_page\"}]}}\n\n"))
		}
	}))
	defer srv.Close()

	tools, err := ProbeMCP(context.Background(), srv.Client(), srv.URL, map[string]string{"Authorization": "Bearer secret-tok"})
	if err != nil {
		t.Fatalf("ProbeMCP error: %v", err)
	}
	if len(tools) != 2 || tools[0] != "search_docs" || tools[1] != "read_page" {
		t.Fatalf("unexpected tools: %v", tools)
	}
}

func TestValidateURLAndSanitizeError(t *testing.T) {
	if _, err := ValidateURL("https://mcp.example.com/mcp"); err != nil {
		t.Fatalf("valid URL rejected: %v", err)
	}
	if _, err := ValidateURL("ftp://bad.example.com"); err == nil {
		t.Fatal("expected error for non-http scheme")
	}
	msg := SanitizeError(http.ErrHandlerTimeout, "super-secret")
	if msg == "" {
		t.Fatal("expected non-empty error message")
	}
	redacted := SanitizeError(errString("failed with super-secret in header"), "super-secret")
	if strings.Contains(redacted, "super-secret") || !strings.Contains(redacted, "[REDACTED]") {
		t.Fatalf("secret not redacted: %q", redacted)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
