package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSenderFormatsGenericWebhookAndNtfy(t *testing.T) {
	var gotCT, gotTitle, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		gotTitle = r.Header.Get("Title")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Generic JSON webhook
	s := New(srv.URL + "/hook")
	if err := s.Send(context.Background(), "b_1", "Daily", "总结完成"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotCT, "application/json") || !strings.Contains(gotBody, `"bot_id":"b_1"`) {
		t.Fatalf("unexpected generic webhook: ct=%q body=%q", gotCT, gotBody)
	}

	// ntfy format
	s2 := New(srv.URL + "/ntfy/topic")
	if err := s2.Send(context.Background(), "b_1", "Daily", "总结完成"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotCT, "text/plain") || gotTitle != "Daily" || gotBody != "总结完成" {
		t.Fatalf("unexpected ntfy push: ct=%q title=%q body=%q", gotCT, gotTitle, gotBody)
	}
}
