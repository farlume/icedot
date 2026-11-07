package oauth

import (
	"net/url"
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
