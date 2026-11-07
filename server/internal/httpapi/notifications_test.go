package httpapi_test

import (
	"strings"
	"testing"

	"icedot.local/server/internal/llm"
)

func TestNotifications(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	tok := e.register("alice")
	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	b := list.Bots[0]

	type resp struct {
		Items []struct{ Key, BotID, Title, Text string }
	}
	var r resp
	if code := e.do("GET", "/api/notifications", tok, nil, &r); code != 200 || len(r.Items) != 0 {
		t.Fatalf("empty: %d %+v", code, r)
	}
	e.send(tok, b.ID, "你好", nil)
	e.do("GET", "/api/notifications", tok, nil, &r)
	if len(r.Items) != 1 || !strings.HasPrefix(r.Items[0].Key, "reply:") || r.Items[0].Text == "" {
		t.Fatalf("after reply: %+v", r)
	}
	key := r.Items[0].Key
	e.do("GET", "/api/notifications", tok, nil, &r)
	if r.Items[0].Key != key {
		t.Fatal("key must stay the same until something new happens")
	}
	// Reading the conversation clears it.
	e.do("POST", "/api/bots/"+b.ID+"/read", tok, nil, nil)
	e.do("GET", "/api/notifications", tok, nil, &r)
	if len(r.Items) != 0 {
		t.Fatalf("after read: %+v", r)
	}
	if code := e.do("GET", "/api/notifications", "", nil, nil); code != 401 {
		t.Fatalf("unauthenticated: %d", code)
	}
}
