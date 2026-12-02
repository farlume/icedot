package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/nightlume/icedot/server/internal/oauth"
	"github.com/nightlume/icedot/server/internal/store"
)

const githubCredKey = "github"

type githubCred struct {
	Token    oauth.Token `json:"token"`
	Username string      `json:"username,omitempty"`
}

// GitHubToken returns the user's decrypted GitHub access token (refreshing if needed),
// or "" if the user has not connected GitHub. Passed as a callback into agent.Runner.
func (s *Server) GitHubToken(ctx context.Context, userID string) string {
	cred, err := s.loadGitHubCred(ctx, userID)
	if err != nil || cred == nil {
		return ""
	}
	return cred.Token.Access
}

func (s *Server) loadGitHubCred(ctx context.Context, userID string) (*githubCred, error) {
	if s.secret == nil {
		return nil, nil
	}
	sealed, err := s.store.Credentials(ctx, userID, githubCredKey)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := s.secret.Open(sealed)
	if err != nil {
		return nil, err
	}
	var c githubCred
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.Token.Access == "" {
		return nil, nil
	}
	return &c, nil
}

func (s *Server) saveGitHubCred(ctx context.Context, userID string, c githubCred) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.store.SetCredentials(ctx, userID, githubCredKey, s.secret.Seal(raw))
}

func (s *Server) fetchGitHubUsername(ctx context.Context, accessToken string) (string, error) {
	base := "https://api.github.com"
	if oauth.APIBase != "" {
		base = oauth.APIBase
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/user", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ice-server")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("无法连接 GitHub：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("GitHub Token 无效或已过期")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var u struct {
		Login string `json:"login"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u); err != nil {
		return "", err
	}
	return u.Login, nil
}

func (s *Server) githubStatus(w http.ResponseWriter, r *http.Request) {
	cred, err := s.loadGitHubCred(r.Context(), currentUser(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	connected := cred != nil && cred.Token.Access != ""
	username := ""
	if cred != nil {
		username = cred.Username
	}
	oauthAvail := s.GitHubOAuth != nil && s.baseURL(r) != ""
	installURL := ""
	if s.GitHubOAuth != nil {
		installURL = s.GitHubOAuth.InstallURL
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connected":       connected,
		"username":        username,
		"oauth_available": oauthAvail,
		"install_url":     installURL,
	})
}

func (s *Server) githubSaveToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "请填写 GitHub Personal Access Token")
		return
	}
	login, err := s.fetchGitHubUsername(r.Context(), req.Token)
	if err != nil {
		writeError(w, http.StatusBadRequest, "github_auth_failed", err.Error())
		return
	}
	if err := s.saveGitHubCred(r.Context(), currentUser(r).ID, githubCred{
		Token:    oauth.Token{Access: req.Token},
		Username: login,
	}); err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connected": true,
		"username":  login,
	})
}

func (s *Server) githubDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteCredentials(r.Context(), currentUser(r).ID, githubCredKey); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) githubStartOAuth(w http.ResponseWriter, r *http.Request) {
	if s.GitHubOAuth == nil {
		writeError(w, http.StatusBadRequest, "oauth_unconfigured", "服务端未配置 GitHub OAuth，请使用 Personal Access Token 连接")
		return
	}
	cb := s.baseURL(r) + "/api/oauth/callback"
	state, verifier := s.flows.Start(currentUser(r).ID, githubCredKey)
	writeJSON(w, http.StatusOK, map[string]any{"url": s.GitHubOAuth.AuthorizeURL(state, cb, verifier)})
}

func (s *Server) githubRepos(w http.ResponseWriter, r *http.Request) {
	cred, err := s.loadGitHubCred(r.Context(), currentUser(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if cred == nil || cred.Token.Access == "" {
		writeError(w, http.StatusBadRequest, "github_not_connected", "请先在「我的」页面连接 GitHub 账号")
		return
	}
	base := "https://api.github.com"
	if oauth.APIBase != "" {
		base = oauth.APIBase
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, base+"/user/repos?sort=updated&per_page=100&affiliation=owner,collaborator,organization_member", nil)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+cred.Token.Access)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ice-server")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "github_error", "连接 GitHub 失败："+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		writeError(w, http.StatusUnauthorized, "github_revoked", "GitHub 授权已失效，请重新连接")
		return
	}
	if resp.StatusCode != http.StatusOK {
		writeError(w, http.StatusBadGateway, "github_error", fmt.Sprintf("GitHub 返回 %s", resp.Status))
		return
	}
	var rawRepos []struct {
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
		Description   string `json:"description"`
		CloneURL      string `json:"clone_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rawRepos); err != nil {
		s.internal(w, r, err)
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	type repoView struct {
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
		Description   string `json:"description,omitempty"`
		CloneURL      string `json:"clone_url"`
	}
	out := make([]repoView, 0, len(rawRepos))
	for _, rr := range rawRepos {
		if q != "" && !strings.Contains(strings.ToLower(rr.FullName), q) && !strings.Contains(strings.ToLower(rr.Description), q) {
			continue
		}
		out = append(out, repoView{
			FullName:      rr.FullName,
			Private:       rr.Private,
			DefaultBranch: rr.DefaultBranch,
			Description:   rr.Description,
			CloneURL:      rr.CloneURL,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": out})
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" && q.Get("setup_action") != "" {
		oauthPage(w, http.StatusOK, page{OK: true, Title: "已设置好", Text: "可访问的仓库已更新，回到 Ice 继续吧。"})
		return
	}
	if mf, ok := s.mcpFlows.Take(state); ok {
		s.finishMCPOAuth(w, r, mf)
		return
	}
	fl, ok := s.flows.Take(state)
	if !ok {
		oauthPage(w, http.StatusBadRequest, page{Title: "链接已失效", Text: "这个授权链接已经用过或过期了，请回到 Ice 重新点击连接。"})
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
	if s.GitHubOAuth == nil {
		oauthPage(w, http.StatusBadRequest, page{Title: "未配置 OAuth", Text: "服务端未配置 GitHub OAuth。"})
		return
	}
	cb := s.baseURL(r) + "/api/oauth/callback"
	tok, err := s.GitHubOAuth.Exchange(r.Context(), s.httpClient, q.Get("code"), cb, fl.Verifier)
	if err != nil {
		s.log.Warn("github oauth exchange failed", "err", err)
		oauthPage(w, http.StatusOK, page{Title: "连接失败", Text: err.Error()})
		return
	}
	login, _ := s.fetchGitHubUsername(r.Context(), tok.Access)
	if err := s.saveGitHubCred(r.Context(), fl.UserID, githubCred{Token: tok, Username: login}); err != nil {
		oauthPage(w, http.StatusInternalServerError, page{Title: "保存失败", Text: "无法保存授权信息。"})
		return
	}
	pg := page{OK: true, Title: "已连接 GitHub", Text: "回到 Ice 即可为智能体选择和克隆仓库。"}
	if s.GitHubOAuth.NeedsInstall(r.Context(), s.httpClient, tok) {
		pg.Text = "还差一步：选择 Ice 可以访问哪些仓库。"
		pg.Link, pg.LinkText = s.GitHubOAuth.InstallURL, "选择仓库"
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
<title>{{.Title}} · Ice</title>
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
	_ = pageTmpl.Execute(w, p)
}
