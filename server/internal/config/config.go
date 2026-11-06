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
	ContextTokens  int           // CONTEXT_TOKENS: history budget before compaction
	MaxSteps       int           // MAX_STEPS: model calls per user turn
	TurnTimeout    time.Duration // TURN_TIMEOUT: wall-clock limit of one turn, e.g. "10m"
	SandboxImage   string        // SANDBOX_IMAGE: Docker image for run_command; "off" disables the sandbox
	SandboxNetwork bool          // SANDBOX_NETWORK=1 lets sandbox commands reach the network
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
		ContextTokens:  envInt("CONTEXT_TOKENS", 128000),
		MaxSteps:       envInt("MAX_STEPS", 16),
		TurnTimeout:    envDuration("TURN_TIMEOUT", 10*time.Minute),
		SandboxImage:   env("SANDBOX_IMAGE", "icedot-sandbox:1"),
		SandboxNetwork: os.Getenv("SANDBOX_NETWORK") == "1",
	}
	c.ImageBaseURL = env("IMAGE_BASE_URL", c.LLMBaseURL)
	c.ImageAPIKey = env("IMAGE_API_KEY", c.LLMAPIKey)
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
