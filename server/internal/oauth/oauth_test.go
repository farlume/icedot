package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestToken(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name            string
		tok             Token
		expired, usable bool
	}{
		{"never expires (OAuth App)", Token{Access: "a"}, false, true},
		{"fresh", Token{Access: "a", Expiry: now.Add(time.Hour)}, false, true},
		{"expiring, refreshable", Token{Access: "a", Refresh: "r", Expiry: now.Add(time.Minute)}, true, true},
		{"expired, no refresh", Token{Access: "a", Expiry: now.Add(-time.Minute)}, true, false},
		{"refresh expired too", Token{Access: "a", Refresh: "r", Expiry: now.Add(-time.Hour), RefreshExpiry: now.Add(-time.Minute)}, true, false},
		{"empty", Token{}, false, false},
	}
	for _, c := range cases {
		if c.tok.Expired(now) != c.expired || c.tok.Usable(now) != c.usable {
			t.Errorf("%s: expired=%v usable=%v", c.name, c.tok.Expired(now), c.tok.Usable(now))
		}
	}
}

func TestFlows(t *testing.T) {
	f := NewFlows()
	state, verifier := f.Start("u1", "github")
	if state == "" || len(verifier) < 43 {
		t.Fatalf("state %q verifier %q", state, verifier)
	}
	fl, ok := f.Take(state)
	if !ok || fl.UserID != "u1" || fl.Skill != "github" || fl.Verifier != verifier {
		t.Fatalf("take: %+v %v", fl, ok)
	}
	if _, ok := f.Take(state); ok {
		t.Fatal("state reused")
	}
	u, _ := url.Parse(GitHub("cid", "sec", "my-app").AuthorizeURL(state, "https://x/cb", verifier))
	if u.Query().Get("code_challenge") != challenge(verifier) || u.Query().Get("client_id") != "cid" {
		t.Fatalf("authorize url: %s", u)
	}
}

func TestFigmaTokenRequests(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		user, pass, ok := r.BasicAuth()
		if !ok || user != "cid" || pass != "sec" || r.Form.Get("client_secret") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":true,"status":401,"message":"Invalid client"}`))
			return
		}
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/v1/oauth/refresh" && r.Form.Get("refresh_token") != "rt" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":true,"status":400,"message":"Invalid refresh token"}`))
			return
		}
		w.Write([]byte(`{"access_token":"figu_x","token_type":"bearer","expires_in":7776000,"refresh_token":"rt"}`))
	}))
	defer srv.Close()
	p := Figma("cid", "sec")
	p.TokenURL, p.RefreshURL = srv.URL+"/v1/oauth/token", srv.URL+"/v1/oauth/refresh"
	ctx := context.Background()
	tok, err := p.Exchange(ctx, srv.Client(), "code", "https://x/cb", "v")
	if err != nil || tok.Access != "figu_x" || tok.Refresh != "rt" || tok.Expired(time.Now()) {
		t.Fatalf("exchange: %+v %v", tok, err)
	}
	if _, err := p.Refresh(ctx, srv.Client(), "rt"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Refresh(ctx, srv.Client(), "gone"); !errors.Is(err, ErrRevoked) {
		t.Fatalf("revoked refresh: %v", err)
	}
	if strings.Join(paths, ",") != "/v1/oauth/token,/v1/oauth/refresh,/v1/oauth/refresh" {
		t.Fatalf("paths: %v", paths)
	}
	bad := Figma("cid", "wrong")
	bad.TokenURL = srv.URL + "/v1/oauth/token"
	if _, err := bad.Exchange(ctx, srv.Client(), "code", "https://x/cb", "v"); err == nil || !strings.Contains(err.Error(), "Invalid client") {
		t.Fatalf("bad secret: %v", err)
	}
}
