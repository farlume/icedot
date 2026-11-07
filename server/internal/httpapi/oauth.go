package httpapi

import (
	"html/template"
	"net/http"
)

// startOAuth begins connecting a skill by browser authorization:
// → {"url": "<authorize url>"}. The app opens it in the browser; the
// provider sends the browser back to /api/oauth/callback.
func (s *Server) startOAuth(w http.ResponseWriter, r *http.Request) {
	sk, c := s.connectorSkill(w, r)
	if sk == nil {
		return
	}
	p := c.OAuth(sk)
	if p == nil || s.PublicURL == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "服务端没有为这个应用配置授权登录，请改用密钥连接")
		return
	}
	state, verifier := s.flows.Start(currentUser(r).ID, sk.Name)
	writeJSON(w, http.StatusOK, map[string]any{"url": p.AuthorizeURL(state, s.callbackURL(), verifier)})
}

func (s *Server) callbackURL() string { return s.PublicURL + "/api/oauth/callback" }

// oauthCallback is where the provider redirects the browser. It is not
// behind auth: the one-time state identifies the user and skill.
func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" && q.Get("setup_action") != "" {
		// Back from a GitHub App's installation page.
		oauthPage(w, http.StatusOK, page{OK: true, Title: "已设置好", Text: "可访问的仓库已更新，回到 icedot 继续吧。"})
		return
	}
	fl, ok := s.flows.Take(state)
	if !ok {
		oauthPage(w, http.StatusBadRequest, page{Title: "链接已失效", Text: "这个授权链接已经用过或过期了，请回到 icedot 重新点「连接」。"})
		return
	}
	if e := q.Get("error"); e != "" {
		text := "你取消了授权，没有连接。"
		if e != "access_denied" {
			text = "授权没有完成：" + firstNonEmpty(q.Get("error_description"), e)
		}
		oauthPage(w, http.StatusOK, page{Title: "没有连接", Text: text})
		return
	}
	sk := s.runner.Skills().For(fl.UserID).Get(fl.Skill)
	c := s.runner.Connectors()
	if sk == nil || c == nil {
		oauthPage(w, http.StatusBadRequest, page{Title: "没有连接", Text: "这个应用已经不存在了。"})
		return
	}
	needsInstall, err := c.Authorize(r.Context(), fl.UserID, sk, q.Get("code"), s.callbackURL(), fl.Verifier)
	if err != nil {
		s.log.Warn("oauth callback", "skill", sk.Name, "err", err)
		oauthPage(w, http.StatusOK, page{Title: "连接失败", Text: err.Error()})
		return
	}
	pg := page{OK: true, Title: "已连接「" + sk.Title + "」", Text: "回到 icedot 就可以让 Bot 使用了。"}
	if needsInstall {
		if p := c.OAuth(sk); p != nil {
			pg.Text = "还差一步：选择 Bot 可以访问哪些仓库。"
			pg.Link, pg.LinkText = p.InstallURL, "选择仓库"
		}
	}
	oauthPage(w, http.StatusOK, pg)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type page struct {
	OK             bool
	Title, Text    string
	Link, LinkText string
}

var pageTmpl = template.Must(template.New("p").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}} · icedot</title>
<style>
:root{color-scheme:light dark;--bg:#f6f5f2;--card:#fff;--ink:#1d1d1f;--muted:#6e6e73;--ok:#2f7d5b;--bad:#b3261e}
@media (prefers-color-scheme:dark){:root{--bg:#141414;--card:#1f1f1f;--ink:#f2f2f2;--muted:#a1a1a6;--ok:#6fcf97;--bad:#f2b8b5}}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:var(--bg);color:var(--ink);font:16px/1.6 -apple-system,BlinkMacSystemFont,"PingFang SC","Noto Sans SC",sans-serif;padding:16px;box-sizing:border-box}
.c{background:var(--card);border-radius:24px;padding:32px 28px;max-width:380px;width:100%;text-align:center}
.i{font-size:40px;line-height:1;color:{{if .OK}}var(--ok){{else}}var(--bad){{end}}}
h1{font-size:20px;margin:16px 0 8px}p{color:var(--muted);margin:0}
a{display:inline-block;margin-top:20px;padding:10px 22px;border-radius:999px;background:var(--ink);color:var(--card);text-decoration:none;font-weight:500}
</style></head><body><div class="c">
<div class="i">{{if .OK}}✓{{else}}!{{end}}</div><h1>{{.Title}}</h1><p>{{.Text}}</p>
{{if .Link}}<a href="{{.Link}}">{{.LinkText}}</a>{{end}}
</div></body></html>`))

func oauthPage(w http.ResponseWriter, status int, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	pageTmpl.Execute(w, p)
}
