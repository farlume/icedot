package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestArkVideoTaskFlow(t *testing.T) {
	var polls atomic.Int32
	var body map[string]any
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/contents/generations/tasks":
			json.NewDecoder(r.Body).Decode(&body)
			w.Write([]byte(`{"id":"cgt-1"}`))
		case r.Method == "GET" && r.URL.Path == "/contents/generations/tasks/cgt-1":
			if polls.Add(1) < 3 {
				w.Write([]byte(`{"id":"cgt-1","status":"running"}`))
				return
			}
			w.Write([]byte(`{"id":"cgt-1","status":"succeeded","content":{"video_url":"` + srv.URL + `/v.mp4"}}`))
		case r.URL.Path == "/v.mp4":
			w.Write([]byte("\x00\x00\x00\x18ftypmp42video"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := NewArkVideo(srv.URL, "k", "ep-v")
	g.Poll = 5 * time.Millisecond
	var seen []string
	data, err := g.GenerateVideo(context.Background(), VideoRequest{Prompt: "猫", FirstFrame: "data:image/png;base64,AA", Duration: 5, Ratio: "adaptive", Audio: true},
		func(s string) { seen = append(seen, s) })
	if err != nil || !strings.Contains(string(data), "ftyp") {
		t.Fatalf("%q %v", data, err)
	}
	content := body["content"].([]any)
	if body["model"] != "ep-v" || body["duration"] != float64(5) || body["watermark"] != false || len(content) != 2 ||
		content[1].(map[string]any)["role"] != "first_frame" {
		t.Fatalf("request body: %v", body)
	}
	if len(seen) != 1 || seen[0] != "running" {
		t.Fatalf("progress %v", seen)
	}
}

func TestArkVideoFailureAndCancel(t *testing.T) {
	deleted := make(chan struct{}, 1)
	status := `{"id":"cgt-2","status":"failed","error":{"code":"InputTextSensitiveContentDetected","message":"bad"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			w.Write([]byte(`{"id":"cgt-2"}`))
		case "DELETE":
			deleted <- struct{}{}
		default:
			w.Write([]byte(status))
		}
	}))
	defer srv.Close()
	g := NewArkVideo(srv.URL, "k", "m")
	g.Poll = 5 * time.Millisecond
	if _, err := g.GenerateVideo(context.Background(), VideoRequest{Prompt: "x"}, nil); err == nil || !strings.Contains(err.Error(), "Sensitive") {
		t.Fatalf("want failure, got %v", err)
	}
	status = `{"id":"cgt-2","status":"queued"}`
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := g.GenerateVideo(ctx, VideoRequest{Prompt: "x"}, nil); err == nil {
		t.Fatal("want ctx error")
	}
	select {
	case <-deleted:
	case <-time.After(time.Second):
		t.Fatal("cancelled task not deleted")
	}
}
