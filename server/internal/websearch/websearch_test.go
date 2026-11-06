package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const page = `<ol id="b_results">
<li class="b_algo" data-id iid=SERP.1><div class="b_tpcn"><a class="tilk" href="https://example.com/x"><cite>example.com</cite></a></div>
<h2><a target="_blank" href="https://example.com/a?x=1&amp;y=2" h="ID=SERP">Deep<strong>Seek</strong> V4 发布</a></h2>
<div class="b_caption"><p class="b_lineclamp2">2026年4月24日 · 百万&nbsp;上下文 <strong>开源</strong></p></div></li>
<li class="b_algo"><h2><a href="https://www.bing.com/ck/a?!&amp;&amp;p=abc&amp;u=a1aHR0cHM6Ly9leGFtcGxlLm9yZy9iP3E9MQ&amp;ntb=1">跳转链接</a></h2></li>
<li class="b_algo"><h2><a href="https://example.com/a?x=1&amp;y=2">重复</a></h2></li>
<li class="b_ans">related</li></ol>`

func TestParseBing(t *testing.T) {
	res := ParseBing(page)
	if len(res) != 2 {
		t.Fatalf("%+v", res)
	}
	if res[0].URL != "https://example.com/a?x=1&y=2" || res[0].Title != "DeepSeek V4 发布" || res[0].Snippet != "2026年4月24日 · 百万 上下文 开源" {
		t.Fatalf("%+v", res[0])
	}
	if res[1].URL != "https://example.org/b?q=1" || res[1].Snippet != "" {
		t.Fatalf("%+v", res[1])
	}
}

func TestBingSearch(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		w.Write([]byte(page))
	}))
	defer srv.Close()
	b := NewBing()
	b.BaseURL = srv.URL
	res, err := b.Search(context.Background(), "deepseek v4", 1, "week")
	if err != nil || len(res) != 1 {
		t.Fatalf("%v %v", res, err)
	}
	if !strings.Contains(got, "q=deepseek+v4") || !strings.Contains(got, "filters=ex1") {
		t.Fatalf("query %s", got)
	}
	if out := Format("q", res); !strings.Contains(out, "1. DeepSeek V4 发布") || !strings.Contains(out, "fetch_url") {
		t.Fatal(out)
	}
}

// ICEDOT_LIVE=1 go test ./internal/websearch -run Live
func TestBingLive(t *testing.T) {
	if os.Getenv("ICEDOT_LIVE") == "" {
		t.Skip("set ICEDOT_LIVE=1 to hit cn.bing.com")
	}
	res, err := NewBing().Search(context.Background(), "DeepSeek V4 发布", 5, "")
	if err != nil || len(res) < 3 {
		t.Fatalf("%v %v", res, err)
	}
	t.Log(Format("DeepSeek V4 发布", res))
}
