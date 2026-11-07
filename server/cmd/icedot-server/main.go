package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/backup"
	"icedot.local/server/internal/config"
	"icedot.local/server/internal/figma"
	"icedot.local/server/internal/files"
	"icedot.local/server/internal/httpapi"
	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/mcp"
	"icedot.local/server/internal/oauth"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/secret"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
	"icedot.local/server/internal/websearch"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "invite":
			os.Exit(inviteCmd(os.Args[2:]))
		case "backup":
			os.Exit(backupCmd(os.Args[2:]))
		case "usage":
			os.Exit(usageCmd(os.Args[2:]))
		}
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := config.FromEnv()
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return err
	}
	// The previous server may still be letting replies finish (SHUTDOWN_GRACE).
	unlock, err := lockDataDir(cfg.DataDir, cfg.ShutdownGrace+60*time.Second, log)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := store.Open(filepath.Join(cfg.DataDir, "icedot.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	// Turns do not survive a restart; don't leave messages stuck "streaming".
	if err := st.FailStreaming(context.Background()); err != nil {
		return err
	}

	var provider llm.Provider
	if cfg.LLMAPIKey == "" {
		log.Warn("LLM_API_KEY not set: using the offline fake model")
		provider = llm.Fake{Delay: 15 * time.Millisecond}
	} else {
		log.Info("model", "base_url", cfg.LLMBaseURL, "model", cfg.LLMModel)
		provider = llm.NewOpenAI(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	}
	var images llm.ImageGenerator
	if cfg.ImageModel != "" && cfg.ImageAPIKey != "" {
		log.Info("image model", "base_url", cfg.ImageBaseURL, "model", cfg.ImageModel)
		images = llm.NewOpenAIImages(cfg.ImageBaseURL, cfg.ImageAPIKey, cfg.ImageModel, cfg.ImageSize)
	}

	reg, serrs := skills.Load(cfg.SkillsDir)
	for _, e := range serrs {
		log.Warn("skipping skill", "err", e)
	}
	log.Info("skills", "dir", cfg.SkillsDir, "loaded", skills.Names(reg.All()))

	userSkills := filepath.Join(cfg.DataDir, "skills")
	opts := agent.Options{ContextTokens: cfg.ContextTokens, MaxSteps: cfg.MaxSteps, TurnTimeout: cfg.TurnTimeout,
		Skills: skills.NewLibrary(reg, userSkills),
		Limits: agent.Limits{Tokens: cfg.DailyTokens, Images: cfg.DailyImages, Videos: cfg.DailyVideos},
		Models: agent.Models{Chat: cfg.LLMModel, Image: cfg.ImageModel, Video: cfg.VideoModel}, JobLimit: cfg.JobTimeout}
	if cfg.Search == "bing" {
		opts.Search = websearch.NewBing()
	}
	if cfg.VideoModel != "" && cfg.VideoAPIKey != "" {
		log.Info("video model", "base_url", cfg.VideoBaseURL, "model", cfg.VideoModel, "audio", cfg.VideoAudio)
		opts.Video = llm.NewArkVideo(cfg.VideoBaseURL, cfg.VideoAPIKey, cfg.VideoModel)
		opts.VideoAudio = cfg.VideoAudio
	}
	if cfg.SandboxImage != "off" {
		sb, err := sandbox.New(context.Background(), sandbox.Config{
			Image: cfg.SandboxImage, Root: filepath.Join(cfg.DataDir, "workspaces"),
			SkillsDir: cfg.SkillsDir, UserSkillsRoot: userSkills, Network: cfg.SandboxNetwork, AllowHosts: cfg.SandboxAllow, AllowCIDRs: cfg.SandboxCIDRs,
			Runtime: cfg.SandboxRuntime,
		})
		if err != nil {
			log.Warn("sandbox disabled: run_command and script-based skills are unavailable", "err", err)
		} else {
			log.Info("sandbox", "image", cfg.SandboxImage, "network", cfg.SandboxNetwork, "runtime", cfg.SandboxRuntime)
			opts.Sandbox = sb
		}
	}

	box, err := secret.Load(os.Getenv("ICEDOT_SECRET_KEY"), filepath.Join(cfg.DataDir, "secret.key"))
	if err != nil {
		return err
	}
	allow, err := mcp.ParseCIDRs(cfg.SandboxCIDRs)
	if err != nil {
		return fmt.Errorf("SANDBOX_ALLOW_CIDRS: %w", err)
	}
	safe := mcp.SafeHTTPClient(allow, 3*time.Minute)
	// The built-in Figma connector answers in-process at oauth.FigmaHost.
	connHTTP := &http.Client{Timeout: safe.Timeout, Transport: figma.Transport(safe.Transport, oauth.FigmaHost, figma.Handler(safe))}
	opts.Connectors = agent.NewConnectors(st, box, connHTTP)
	var providers []*oauth.Provider
	if cfg.GitHubClientID != "" && cfg.GitHubSecret != "" {
		providers = append(providers, oauth.GitHub(cfg.GitHubClientID, cfg.GitHubSecret, cfg.GitHubAppSlug))
	}
	if cfg.FigmaClientID != "" && cfg.FigmaSecret != "" {
		providers = append(providers, oauth.Figma(cfg.FigmaClientID, cfg.FigmaSecret))
	}
	switch {
	case len(providers) == 0:
	case cfg.PublicURL == "":
		log.Warn("OAuth client ids are set but PUBLIC_URL is not; browser authorization is disabled")
	default:
		opts.Connectors.SetOAuth(providers...)
		for _, p := range providers {
			log.Info("oauth", "provider", p.Name, "callback", cfg.PublicURL+"/api/oauth/callback")
		}
	}

	fs := &files.Service{Dir: filepath.Join(cfg.DataDir, "files"), Store: st}
	runner := agent.NewRunner(st, fs, provider, images, opts, log)
	api := httpapi.New(st, fs, runner, log)
	api.Registration = cfg.Registration
	api.PublicURL = cfg.PublicURL
	log.Info("registration", "mode", cfg.Registration)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Scheduled tasks and finished background jobs wake bots up.
	go runner.RunBackground(ctx)
	if cfg.BackupInterval > 0 {
		bc := backupConfig(cfg)
		if backup.Inside(bc.Dir, cfg.DataDir) {
			log.Warn("backups are on the same disk as the data; set BACKUP_DIR to another disk", "dir", bc.Dir)
		}
		log.Info("backup", "dir", bc.Dir, "every", cfg.BackupInterval, "keep", bc.Keep, "workspaces", bc.Workspaces)
		go backup.Loop(ctx, st, bc, cfg.BackupInterval, func(path string, err error) {
			if err != nil {
				log.Error("backup failed", "err", err)
			} else {
				log.Info("backup done", "path", path)
			}
		})
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	log.Info("shutting down")
	// Settle turns first, while HTTP still serves their streams: new messages
	// are refused, running replies get SHUTDOWN_GRACE to finish, the rest are
	// interrupted. A turn left running would write history while the next
	// process already serves the same bots (it waits for the data-dir lock).
	runner.Shutdown(cfg.ShutdownGrace, 10*time.Second)
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	return nil
}

// lockDataDir makes sure only one server uses a data directory: a process
// still finishing its shutdown must be gone before this one marks unfinished
// replies as failed and starts taking messages.
func lockDataDir(dir string, wait time.Duration, log *slog.Logger) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for logged := false; ; {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", dir, err)
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("另一个 icedot-server 正在使用 %s", dir)
		}
		if !logged {
			log.Info("waiting for the previous server to exit", "dir", dir)
			logged = true
		}
		time.Sleep(200 * time.Millisecond)
	}
}
