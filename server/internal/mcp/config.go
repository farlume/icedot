// Package mcp is a small Model Context Protocol client for remote servers
// (Streamable HTTP transport) plus the ".mcp.json" file that lets a skill
// bring its own connections.
//
// A skill folder may hold a .mcp.json in the format Claude Code and Codex
// plugins use, with icedot's optional "credentials" section describing the
// ${VARS} the user has to fill in:
//
//	{
//	  "mcpServers": {
//	    "amap": {"type": "http", "url": "https://mcp.amap.com/mcp?key=${AMAP_KEY}",
//	             "headers": {}, "autoApprove": ["maps_weather"]}
//	  },
//	  "credentials": {
//	    "AMAP_KEY": {"title": "高德 Web 服务 Key", "help": "…", "url": "https://console.amap.com/dev/key/app"}
//	  }
//	}
//
// Only remote servers are supported: icedot runs on a server shared by many
// users, so local "command" servers would have to live in the sandbox.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Config is a parsed .mcp.json.
type Config struct {
	Servers     []*Server    `json:"servers"`
	Credentials []Credential `json:"credentials"` // every ${VAR} the servers use, in name order
}

// Server is one remote MCP server.
type Server struct {
	Name        string            `json:"name"`
	URL         string            `json:"-"` // may contain ${VARS}; never shown to the model
	Headers     map[string]string `json:"-"`
	AutoApprove []string          `json:"-"` // tools that may write without asking the user
	Host        string            `json:"host"`
}

// Credential is a value the user supplies, referenced as ${NAME}.
type Credential struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Help  string `json:"help,omitempty"`
	URL   string `json:"url,omitempty"` // where to get it
	// OAuth names a server-configured OAuth provider ("github") that can
	// fill this value by having the user authorize in the browser.
	OAuth string `json:"oauth,omitempty"`
}

var (
	reVar        = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	reServerName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
)

// Parse reads a .mcp.json.
func Parse(data []byte) (*Config, error) {
	var raw struct {
		Servers map[string]struct {
			Type        string            `json:"type"`
			URL         string            `json:"url"`
			Command     string            `json:"command"`
			Headers     map[string]string `json:"headers"`
			AutoApprove []string          `json:"autoApprove"`
		} `json:"mcpServers"`
		Credentials map[string]struct {
			Title string `json:"title"`
			Help  string `json:"help"`
			URL   string `json:"url"`
			OAuth string `json:"oauth"`
		} `json:"credentials"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf(".mcp.json: %w", err)
	}
	if len(raw.Servers) == 0 {
		return nil, errors.New(".mcp.json: no mcpServers")
	}
	c := &Config{Credentials: []Credential{}}
	vars := map[string]bool{}
	for name, s := range raw.Servers {
		if !reServerName.MatchString(name) {
			return nil, fmt.Errorf(".mcp.json: server name %q must be lowercase letters, digits, - or _", name)
		}
		switch {
		case s.Command != "":
			return nil, fmt.Errorf(".mcp.json: server %s runs a local command; icedot only connects to remote (http) MCP servers", name)
		case s.Type != "" && s.Type != "http" && s.Type != "streamable-http":
			return nil, fmt.Errorf(".mcp.json: server %s: transport %q is not supported (use \"http\")", name, s.Type)
		}
		u, err := url.Parse(reVar.ReplaceAllString(s.URL, "x"))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return nil, fmt.Errorf(".mcp.json: server %s needs an http(s) url", name)
		}
		srv := &Server{Name: name, URL: s.URL, Headers: s.Headers, AutoApprove: s.AutoApprove, Host: u.Hostname()}
		for _, m := range reVar.FindAllStringSubmatch(s.URL, -1) {
			vars[m[1]] = true
		}
		for _, v := range s.Headers {
			for _, m := range reVar.FindAllStringSubmatch(v, -1) {
				vars[m[1]] = true
			}
		}
		c.Servers = append(c.Servers, srv)
	}
	sort.Slice(c.Servers, func(i, j int) bool { return c.Servers[i].Name < c.Servers[j].Name })
	for v := range vars {
		d := raw.Credentials[v]
		cr := Credential{Name: v, Title: strings.TrimSpace(d.Title), Help: strings.TrimSpace(d.Help), URL: d.URL, OAuth: strings.TrimSpace(d.OAuth)}
		if cr.Title == "" {
			cr.Title = v
		}
		c.Credentials = append(c.Credentials, cr)
	}
	sort.Slice(c.Credentials, func(i, j int) bool { return c.Credentials[i].Name < c.Credentials[j].Name })
	return c, nil
}

// Uses reports whether the server's url or headers reference ${name}.
func (s *Server) Uses(name string) bool {
	ref := "${" + name + "}"
	if strings.Contains(s.URL, ref) {
		return true
	}
	for _, v := range s.Headers {
		if strings.Contains(v, ref) {
			return true
		}
	}
	return false
}

// Missing lists the credentials values lacks.
func (c *Config) Missing(values map[string]string) []string {
	var out []string
	for _, cr := range c.Credentials {
		if strings.TrimSpace(values[cr.Name]) == "" {
			out = append(out, cr.Name)
		}
	}
	return out
}

// Endpoint is a server with its credentials filled in.
type Endpoint struct {
	Server  *Server
	URL     string
	Headers map[string]string
	secrets []string // filled-in values, scrubbed from errors
}

// Fill substitutes values into the server's url and headers. Values in the
// URL are query-escaped.
func (s *Server) Fill(values map[string]string) Endpoint {
	e := Endpoint{Server: s, Headers: map[string]string{}}
	e.URL = reVar.ReplaceAllStringFunc(s.URL, func(m string) string {
		v := values[m[2:len(m)-1]]
		if v != "" {
			e.secrets = append(e.secrets, v, url.QueryEscape(v))
		}
		return url.QueryEscape(v)
	})
	for k, v := range s.Headers {
		e.Headers[k] = reVar.ReplaceAllStringFunc(v, func(m string) string {
			v := values[m[2:len(m)-1]]
			if v != "" {
				e.secrets = append(e.secrets, v)
			}
			return v
		})
	}
	return e
}

// Scrub removes the endpoint's secrets and URL from s (error texts often
// quote the request URL).
func (e Endpoint) Scrub(s string) string {
	s = strings.ReplaceAll(s, e.URL, e.Server.Host)
	for _, v := range e.secrets {
		if len(v) >= 4 {
			s = strings.ReplaceAll(s, v, "***")
		}
	}
	return s
}

// AutoApproved reports whether a tool may run without asking the user.
func (s *Server) AutoApproved(tool string) bool {
	for _, t := range s.AutoApprove {
		if t == tool || t == "*" {
			return true
		}
	}
	return false
}
