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
	Addr              string        // ICE_ADDR (fallback ICEDOT_ADDR), default :8081
	DataDir           string        // ICE_DATA_DIR (fallback ICEDOT_DATA_DIR), default ./data
	BinDir            string        // ICE_BIN_DIR: directory holding cross-compiled ice-{os}-{arch} binaries for /downloads/
	Registration      string        // REGISTRATION: "invite" (default), "open", or "closed"
	DeviceTurnTimeout time.Duration // DEVICE_TURN_TIMEOUT: wall-clock limit of one turn, default 1h
	SetupTimeout      time.Duration // SETUP_TIMEOUT: wall-clock limit of agent setup/init script, default 15m
	ShutdownGrace     time.Duration // SHUTDOWN_GRACE: how long running replies may finish on SIGTERM
	PublicURL         string        // PUBLIC_URL: public URL for install.sh and GitHub OAuth callbacks
	GitHubClientID    string        // GITHUB_CLIENT_ID: optional GitHub App / OAuth App
	GitHubSecret      string        // GITHUB_CLIENT_SECRET
	GitHubAppSlug     string        // GITHUB_APP_SLUG
	GoogleClientID    string        // GOOGLE_CLIENT_ID: optional Google Workspace OAuth 2.0 Client
	GoogleSecret      string        // GOOGLE_CLIENT_SECRET
	NotifyWebhookURL  string        // NOTIFY_WEBHOOK_URL: optional push webhook (ntfy, Feishu, Slack/Discord, generic JSON)

	BackupDir      string        // BACKUP_DIR: where snapshots go; default <data>/backups
	BackupInterval time.Duration // BACKUP_INTERVAL: default 24h; "off" disables
	BackupKeep     int           // BACKUP_KEEP: snapshots kept, default 7
}

func FromEnv() Config {
	LoadDotEnv(".env")
	c := Config{
		Addr:              envAny(":8081", "ICE_ADDR", "ICEDOT_ADDR"),
		DataDir:           envAny("./data", "ICE_DATA_DIR", "ICEDOT_DATA_DIR"),
		BinDir:            env("ICE_BIN_DIR", "./dist"),
		Registration:      env("REGISTRATION", "invite"),
		DeviceTurnTimeout: envDuration("DEVICE_TURN_TIMEOUT", time.Hour),
		SetupTimeout:      envDuration("SETUP_TIMEOUT", 15*time.Minute),
		ShutdownGrace:     envDuration("SHUTDOWN_GRACE", 2*time.Minute),
		PublicURL:         strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		GitHubClientID:    os.Getenv("GITHUB_CLIENT_ID"),
		GitHubSecret:      os.Getenv("GITHUB_CLIENT_SECRET"),
		GitHubAppSlug:     os.Getenv("GITHUB_APP_SLUG"),
		GoogleClientID:    os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:      os.Getenv("GOOGLE_CLIENT_SECRET"),
		NotifyWebhookURL:  strings.TrimSpace(os.Getenv("NOTIFY_WEBHOOK_URL")),
	}
	c.BackupDir = env("BACKUP_DIR", strings.TrimRight(c.DataDir, "/")+"/backups")
	c.BackupInterval = envDuration("BACKUP_INTERVAL", 24*time.Hour)
	switch strings.ToLower(strings.TrimSpace(os.Getenv("BACKUP_INTERVAL"))) {
	case "0", "off", "false", "no", "none":
		c.BackupInterval = 0
	}
	c.BackupKeep = envInt("BACKUP_KEEP", 7)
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

func envAny(def string, keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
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
