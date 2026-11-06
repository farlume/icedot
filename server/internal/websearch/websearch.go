// Package websearch finds web pages for the bots' web_search tool.
package websearch

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Result is one search hit.
type Result struct {
	Title, URL, Snippet string
}

// Searcher runs a web search. recency is "", "day", "week" or "month".
type Searcher interface {
	Search(ctx context.Context, query string, count int, recency string) ([]Result, error)
}

// Bing scrapes Bing's result page. It needs no key, which also means it can
// break when the page changes or Bing asks for a captcha; an API-backed
// Searcher can replace it without touching the tool.
type Bing struct {
	BaseURL string // default https://www.bing.com (cn.bing.com sometimes bounces to a home page)
	HTTP    *http.Client
}

func NewBing() *Bing {
	return &Bing{BaseURL: "https://www.bing.com", HTTP: &http.Client{Timeout: 15 * time.Second}}
}

var bingRecency = map[string]string{"day": `ex1:"ez1"`, "week": `ex1:"ez2"`, "month": `ex1:"ez3"`}

func (b *Bing) Search(ctx context.Context, query string, count int, recency string) ([]Result, error) {
	q := url.Values{"q": {query}, "setlang": {"zh-CN"}, "mkt": {"zh-CN"}}
	if f := bingRecency[recency]; f != "" {
		q.Set("filters", f)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.BaseURL+"/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := b.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("搜索服务返回 HTTP %d", resp.StatusCode)
	}
	if resp.Request.URL.Path != "/search" {
		return nil, errors.New("搜索服务暂时不可用（被重定向），稍后再试")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	res := ParseBing(string(page))
	if len(res) == 0 {
		if strings.Contains(string(page), "b_algo") || strings.Contains(string(page), "captcha") {
			return nil, errors.New("搜索结果页无法解析（可能被要求验证），稍后再试")
		}
		return nil, nil
	}
	if count > 0 && len(res) > count {
		res = res[:count]
	}
	return res, nil
}

var (
	reStart   = regexp.MustCompile(`<li class="b_algo"`)
	reLink    = regexp.MustCompile(`(?s)<h2[^>]*>\s*<a[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reSnippet = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	reTags    = regexp.MustCompile(`<[^>]+>`)
	reSpaces  = regexp.MustCompile(`\s+`)
)

// ParseBing extracts organic results from a Bing result page.
func ParseBing(page string) []Result {
	var out []Result
	seen := map[string]bool{}
	starts := reStart.FindAllStringIndex(page, -1)
	for i, st := range starts {
		end := len(page)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		item := page[st[0]:end]
		m := reLink.FindStringSubmatch(item)
		if m == nil {
			continue
		}
		link := realURL(html.UnescapeString(m[1]))
		if !strings.HasPrefix(link, "http") || seen[link] {
			continue
		}
		seen[link] = true
		r := Result{Title: text(m[2]), URL: link}
		if p := reSnippet.FindStringSubmatch(item); p != nil {
			r.Snippet = text(p[1])
		}
		out = append(out, r)
	}
	return out
}

// realURL unwraps Bing's click-tracking links (…/ck/a?…&u=a1<base64url>).
func realURL(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.HasSuffix(u.Host, "bing.com") || !strings.HasPrefix(u.Path, "/ck/") {
		return link
	}
	enc := strings.TrimPrefix(u.Query().Get("u"), "a1")
	if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(enc, "=")); err == nil {
		return string(b)
	}
	return link
}

func text(s string) string {
	s = html.UnescapeString(reTags.ReplaceAllString(s, ""))
	s = strings.ReplaceAll(s, " ", " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

// Format renders results for the model.
func Format(query string, res []Result) string {
	if len(res) == 0 {
		return "没有搜到「" + query + "」的结果，换个关键词试试（更短、换同义词或换成英文）。"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "「%s」的搜索结果：\n", query)
	for i, r := range res {
		fmt.Fprintf(&b, "\n%d. %s\n   %s\n", i+1, r.Title, r.URL)
		if r.Snippet != "" {
			fmt.Fprintf(&b, "   %s\n", r.Snippet)
		}
	}
	b.WriteString("\n摘要可能不完整或过时：需要细节、数字或原话时，用 fetch_url 打开最相关的一两个链接核实。回答时注明来源链接。")
	return b.String()
}
