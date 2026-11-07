// Package config reads server settings from environment variables, after
// loading an optional .env file from the working directory.
package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr           string        // ICEDOT_ADDR
	DataDir        string        // ICEDOT_DATA_DIR
	SkillsDir      string        // SKILLS_DIR: folders with SKILL.md
	LLMBaseURL     string        // LLM_BASE_URL (OpenAI-compatible chat completions)
	LLMAPIKey      string        // LLM_API_KEY; empty → offline fake model
	LLMModel       string        // LLM_MODEL
	ImageBaseURL   string        // IMAGE_BASE_URL; defaults to LLM_BASE_URL
	ImageAPIKey    string        // IMAGE_API_KEY; defaults to LLM_API_KEY
	ImageModel     string        // IMAGE_MODEL; empty disables generate_image
	ImageSize      string        // IMAGE_SIZE; empty lets the provider choose
	Registration   string        // REGISTRATION: "invite" (default; needs an invite code), "open" or "closed"
	Search         string        // SEARCH: web_search backend, "bing" (default, no key) or "off"
	VideoModel     string        // VIDEO_MODEL: Ark Seedance model or endpoint id; empty disables generate_video
	VideoBaseURL   string        // VIDEO_BASE_URL; defaults to IMAGE_BASE_URL
	VideoAPIKey    string        // VIDEO_API_KEY; defaults to IMAGE_API_KEY
	VideoAudio     bool          // VIDEO_AUDIO: the video model can generate sound (false for Seedance 1.x)
	ContextTokens  int           // CONTEXT_TOKENS: history budget before compaction
	MaxSteps       int           // MAX_STEPS: model calls per user turn
	TurnTimeout    time.Duration // TURN_TIMEOUT: wall-clock limit of one turn, e.g. "10m"
	ShutdownGrace  time.Duration // SHUTDOWN_GRACE: how long running replies may finish on SIGTERM before they are interrupted
	SandboxImage   string        // SANDBOX_IMAGE: Docker image for run_command; "off" disables the sandbox
	SandboxNetwork string        // SANDBOX_NETWORK: "public" (default; internet via a proxy that blocks private addresses) or "none"
	SandboxAllow   string        // SANDBOX_ALLOW_HOSTS: optional comma-separated domains the sandbox may reach
	SandboxCIDRs   string        // SANDBOX_ALLOW_CIDRS: extra ranges treated as public, e.g. 198.18.0.0/15 behind fake-IP DNS
	PublicURL      string        // PUBLIC_URL: how browsers reach this server, e.g. https://icedot.example.com (OAuth callbacks)
	GitHubClientID string        // GITHUB_CLIENT_ID: GitHub App (or OAuth App) for the github connected app
	GitHubSecret   string        // GITHUB_CLIENT_SECRET
	GitHubAppSlug  string        // GITHUB_APP_SLUG: optional; sends users on to install the app on their repos
	FigmaClientID  string        // FIGMA_CLIENT_ID: Figma OAuth app for the figma connected app
	FigmaSecret    string        // FIGMA_CLIENT_SECRET
	SandboxRuntime string        // SANDBOX_RUNTIME: optional Docker runtime for sandbox commands, e.g. "runsc" (gVisor)
	JobTimeout     time.Duration // JOB_TIMEOUT: longest a background job may run, default 72h

	BackupDir        string        // BACKUP_DIR: where snapshots go; default <data>/backups (better: another disk)
	BackupInterval   time.Duration // BACKUP_INTERVAL: time between snapshots, default 24h; "off" disables
	BackupKeep       int           // BACKUP_KEEP: snapshots kept, default 7
	BackupWorkspaces bool          // BACKUP_WORKSPACES: also back up the bots' workspaces

	DailyTokens int // DAILY_TOKEN_LIMIT: model tokens per user per day (cache hits not counted); 0 = no limit
	DailyImages int // DAILY_IMAGE_LIMIT: generated images per user per day; 0 = no limit
	DailyVideos int // DAILY_VIDEO_LIMIT: generated videos per user per day; 0 = no limit
}

func FromEnv() Config {
	LoadDotEnv(".env")
	c := Config{
		Addr:           env("ICEDOT_ADDR", ":8080"),
		DataDir:        env("ICEDOT_DATA_DIR", "./data"),
		SkillsDir:      env("SKILLS_DIR", "./skills"),
		LLMBaseURL:     env("LLM_BASE_URL", "https://api.deepseek.com"),
		LLMAPIKey:      os.Getenv("LLM_API_KEY"),
		LLMModel:       env("LLM_MODEL", "deepseek-flash"),
		ImageModel:     os.Getenv("IMAGE_MODEL"),
		ImageSize:      os.Getenv("IMAGE_SIZE"),
		VideoModel:     os.Getenv("VIDEO_MODEL"),
		VideoAudio:     env("VIDEO_AUDIO", "true") != "false",
		Search:         env("SEARCH", "bing"),
		Registration:   env("REGISTRATION", "invite"),
		ContextTokens:  envInt("CONTEXT_TOKENS", 128000),
		MaxSteps:       envInt("MAX_STEPS", 40),
		TurnTimeout:    envDuration("TURN_TIMEOUT", 20*time.Minute),
		ShutdownGrace:  envDuration("SHUTDOWN_GRACE", 2*time.Minute),
		SandboxImage:   env("SANDBOX_IMAGE", "icedot-sandbox:3"),
		SandboxNetwork: sandboxNetwork(os.Getenv("SANDBOX_NETWORK")),
		SandboxAllow:   os.Getenv("SANDBOX_ALLOW_HOSTS"),
		SandboxCIDRs:   os.Getenv("SANDBOX_ALLOW_CIDRS"),
		PublicURL:      strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		GitHubClientID: os.Getenv("GITHUB_CLIENT_ID"),
		GitHubSecret:   os.Getenv("GITHUB_CLIENT_SECRET"),
		GitHubAppSlug:  os.Getenv("GITHUB_APP_SLUG"),
		FigmaClientID:  os.Getenv("FIGMA_CLIENT_ID"),
		FigmaSecret:    os.Getenv("FIGMA_CLIENT_SECRET"),
	}
	c.SandboxRuntime = strings.TrimSpace(os.Getenv("SANDBOX_RUNTIME"))
	c.JobTimeout = envDuration("JOB_TIMEOUT", 72*time.Hour)
	c.BackupDir = env("BACKUP_DIR", strings.TrimRight(c.DataDir, "/")+"/backups")
	c.BackupInterval = envDuration("BACKUP_INTERVAL", 24*time.Hour)
	switch strings.ToLower(strings.TrimSpace(os.Getenv("BACKUP_INTERVAL"))) {
	case "0", "off", "false", "no", "none":
		c.BackupInterval = 0
	}
	c.BackupKeep = envInt("BACKUP_KEEP", 7)
	c.BackupWorkspaces = env("BACKUP_WORKSPACES", "false") == "true"
	c.DailyTokens = envInt("DAILY_TOKEN_LIMIT", 0)
	c.DailyImages = envInt("DAILY_IMAGE_LIMIT", 0)
	c.DailyVideos = envInt("DAILY_VIDEO_LIMIT", 0)
	c.ImageBaseURL = env("IMAGE_BASE_URL", c.LLMBaseURL)
	c.ImageAPIKey = env("IMAGE_API_KEY", c.LLMAPIKey)
	c.VideoBaseURL = env("VIDEO_BASE_URL", c.ImageBaseURL)
	c.VideoAPIKey = env("VIDEO_API_KEY", c.ImageAPIKey)
	return c
}

// LoadDotEnv sets KEY=VALUE pairs from path without overriding variables that
// are already set in the real environment.
func LoadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
		return v
	}
	return def
}

func envDuration(k string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(k)); err == nil && d > 0 {
		return d
	}
	return def
}

func sandboxNetwork(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "false", "off", "none", "no":
		return "none"
	}
	return "public"
}
