package httpapi_test

import (
	"context"
	"testing"

	"icedot.local/server/internal/httpapi"
	"icedot.local/server/internal/llm"
)

func TestInviteRegistration(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	e.api.Registration = httpapi.RegisterInvite
	reg := func(name, code string) (int, string) {
		var ae apiErr
		n := e.do("POST", "/api/auth/register", "", map[string]string{"username": name, "password": "secret1", "invite_code": code}, &ae)
		return n, ae.Error.Code
	}
	var opts struct{ Registration string }
	if e.do("GET", "/api/auth/options", "", nil, &opts); opts.Registration != "invite" {
		t.Fatalf("options: %+v", opts)
	}
	if n, c := reg("newbie1", ""); n != 400 || c != "invite_required" {
		t.Fatalf("no code: %d %s", n, c)
	}
	if n, c := reg("newbie1", "ZZZZ-ZZZZ"); n != 400 || c != "invalid_invite" {
		t.Fatalf("bad code: %d %s", n, c)
	}
	inv, err := e.st.CreateInvite(context.Background(), 1, 0, "test")
	if err != nil {
		t.Fatal(err)
	}
	e.api.Registration = httpapi.RegisterOpen
	e.register("taken")
	e.api.Registration = httpapi.RegisterInvite
	// A taken username does not use up the code.
	if n, c := reg("taken", inv.Code); n != 409 || c != "username_taken" {
		t.Fatalf("taken: %d %s", n, c)
	}
	// Lowercase, without the dash, still works.
	if n, _ := reg("newbie1", toLower(inv.Code)); n != 201 {
		t.Fatalf("good code: %d", n)
	}
	if n, c := reg("newbie2", inv.Display()); n != 400 || c != "invalid_invite" {
		t.Fatalf("used code: %d %s", n, c)
	}
	e.api.Registration = httpapi.RegisterClosed
	if n, c := reg("newbie3", inv.Code); n != 403 || c != "registration_closed" {
		t.Fatalf("closed: %d %s", n, c)
	}
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
