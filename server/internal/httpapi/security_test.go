package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nightlume/icedot/server/internal/device"
)

func TestInstallScriptRejectsUntrustedForwardedHostAndShellInjection(t *testing.T) {
	e := newEnv(t)
	h := e.api.Handler()

	// 1. Untrusted public client trying to spoof X-Forwarded-Host must be ignored.
	req := httptest.NewRequest(http.MethodGet, "http://ice.example.com/install.sh", nil)
	req.RemoteAddr = "203.0.113.9:54321"
	req.Host = "ice.example.com"
	req.Header.Set("X-Forwarded-Host", "evil.attacker.tld")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "evil.attacker.tld") {
		t.Fatalf("untrusted X-Forwarded-Host leaked into install.sh:\n%s", body)
	}
	if !strings.Contains(body, "SERVER='http://ice.example.com'") {
		t.Fatalf("expected single-quoted legitimate server URL, got:\n%s", body)
	}

	// 2. Trusted loopback reverse proxy header with shell metacharacters must be rejected, not expanded.
	req2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8081/install.sh", nil)
	req2.RemoteAddr = "127.0.0.1:54321"
	req2.Host = "evil$(id).example.com"
	req2.Header.Set("X-Forwarded-Host", "evil$(whoami).example.com")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("malicious Host status = %d, want 400 (body=%q)", rec2.Code, rec2.Body.String())
	}

	// 3. Trusted loopback proxy with clean HTTPS forwarded headers succeeds with single-quoted literal.
	req3 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8081/install.sh", nil)
	req3.RemoteAddr = "127.0.0.1:54321"
	req3.Header.Set("X-Forwarded-Host", "ice.example.com:8443")
	req3.Header.Set("X-Forwarded-Proto", "https")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("trusted proxy status = %d, want 200", rec3.Code)
	}
	if !strings.Contains(rec3.Body.String(), "SERVER='https://ice.example.com:8443'") {
		t.Fatalf("expected forwarded HTTPS baseURL, got:\n%s", rec3.Body.String())
	}

	// 4. PowerShell installer escapes single quotes and strips newlines in token.
	req4 := httptest.NewRequest(http.MethodGet, "http://ice.example.com/install.ps1?token=pair_123'bad", nil)
	req4.RemoteAddr = "203.0.113.9:54321"
	req4.Host = "ice.example.com"
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("ps1 status = %d, want 200", rec4.Code)
	}
	if !strings.Contains(rec4.Body.String(), "$Token  = 'pair_123''bad'") {
		t.Fatalf("expected PowerShell escaped single quote in token, got:\n%s", rec4.Body.String())
	}
}

func TestHubResolveRPCEnforcesDeviceOwnership(t *testing.T) {
	hub := device.NewHub()
	out, cleanup := hub.Connect("dev_owner")
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	type res struct {
		resp *device.GetLogsResponse
		err  error
	}
	done := make(chan res, 1)
	go func() {
		r, err := hub.GetLogs(ctx, "dev_owner", "rpc_1", 10)
		done <- res{r, err}
	}()

	// Wait until the outbound RPC event is queued on dev_owner's stream.
	select {
	case <-out:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for outbound RPC")
	}

	// A different device must NOT be able to resolve dev_owner's RPC.
	if hub.ResolveRPC("dev_other", "rpc_1", json.RawMessage(`{"lines":["spoofed"]}`)) {
		t.Fatal("ResolveRPC allowed mismatched deviceID to resolve RPC")
	}

	// The owning device resolves it normally.
	if !hub.ResolveRPC("dev_owner", "rpc_1", json.RawMessage(`{"lines":["legit"]}`)) {
		t.Fatal("ResolveRPC rejected legitimate owner deviceID")
	}

	got := <-done
	if got.err != nil {
		t.Fatalf("GetLogs error: %v", got.err)
	}
	if len(got.resp.Lines) != 1 || got.resp.Lines[0] != "legit" {
		t.Fatalf("unexpected logs response: %+v", got.resp)
	}
}
