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

	"github.com/nightlume/icedot/server/internal/agent"
	"github.com/nightlume/icedot/server/internal/backup"
	"github.com/nightlume/icedot/server/internal/config"
	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/httpapi"
	"github.com/nightlume/icedot/server/internal/notify"
	"github.com/nightlume/icedot/server/internal/oauth"
	"github.com/nightlume/icedot/server/internal/secret"
	"github.com/nightlume/icedot/server/internal/store"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "invite":
			os.Exit(inviteCmd(os.Args[2:]))
		case "backup":
			os.Exit(backupCmd(os.Args[2:]))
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
	unlock, err := lockDataDir(cfg.DataDir, cfg.ShutdownGrace+60*time.Second, log)
	if err != nil {
		return err
	}
	defer unlock()

	st, err := store.Open(filepath.Join(cfg.DataDir, "ice.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	if err := st.FailStreaming(context.Background()); err != nil {
		return err
	}

	secretKey := os.Getenv("ICE_SECRET_KEY")
	if secretKey == "" {
		secretKey = os.Getenv("ICEDOT_SECRET_KEY")
	}
	box, err := secret.Load(secretKey, filepath.Join(cfg.DataDir, "secret.key"))
	if err != nil {
		return err
	}

	fs := &files.Service{Dir: filepath.Join(cfg.DataDir, "files"), Store: st}
	hub := device.NewHub()
	notifier := notify.New(cfg.NotifyWebhookURL)
	if notifier != nil {
		log.Info("push webhook enabled")
	}

	// Create runner first with placeholder GitHubToken; bind api.GitHubToken below.
	var api *httpapi.Server
	opts := agent.Options{
		Devices:           hub,
		DeviceTurnTimeout: cfg.DeviceTurnTimeout,
		SetupTimeout:      cfg.SetupTimeout,
		Secret:            box,
		GitHubToken: func(ctx context.Context, userID string) string {
			if api == nil {
				return ""
			}
			return api.GitHubToken(ctx, userID)
		},
		MCPServers: func(ctx context.Context, userID string, connectorIDs []string) []device.MCPServerConfig {
			if api == nil {
				return nil
			}
			return api.MCPServersForBot(ctx, userID, connectorIDs)
		},
		OnBotEvent: func(userID, botID, kind string) {
			if api != nil {
				api.NotifyUser(userID, "bot_changed", map[string]any{"bot_id": botID, "kind": kind})
			}
			if kind == "turn_end" && notifier != nil {
				go func() {
					nctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if b, err := st.Bot(nctx, userID, botID); err == nil && b.Unread {
						preview := ""
						if b.LastMessagePreview != nil {
							preview = *b.LastMessagePreview
						}
						if perr := notifier.Send(nctx, b.ID, b.Name, preview); perr != nil {
							log.Warn("push webhook failed", "bot", botID, "err", perr)
						}
					}
				}()
			}
		},
	}
	runner := agent.NewRunner(st, fs, opts, log)
	api = httpapi.New(st, fs, runner, box, log)
	api.Registration = cfg.Registration
	api.PublicURL = cfg.PublicURL
	api.BinDir = cfg.BinDir
	if cfg.GitHubClientID != "" && cfg.GitHubSecret != "" {
		api.GitHubOAuth = oauth.GitHub(cfg.GitHubClientID, cfg.GitHubSecret, cfg.GitHubAppSlug)
		log.Info("github oauth enabled", "app_slug", cfg.GitHubAppSlug)
	}
	if cfg.GoogleClientID != "" && cfg.GoogleSecret != "" {
		api.GoogleOAuth = oauth.Google(cfg.GoogleClientID, cfg.GoogleSecret)
		log.Info("google workspace oauth enabled")
	}
	log.Info("ice-server starting", "addr", cfg.Addr, "data_dir", cfg.DataDir, "bin_dir", cfg.BinDir, "registration", cfg.Registration)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go runner.RunBackground(ctx)
	if cfg.BackupInterval > 0 {
		bc := backupConfig(cfg)
		if backup.Inside(bc.Dir, cfg.DataDir) {
			log.Warn("backups are on the same disk as data; set BACKUP_DIR to another disk", "dir", bc.Dir)
		}
		log.Info("backup", "dir", bc.Dir, "every", cfg.BackupInterval, "keep", bc.Keep)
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
	runner.Shutdown(cfg.ShutdownGrace, 10*time.Second)
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	return nil
}

func lockDataDir(dir string, wait time.Duration, log *slog.Logger) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for logged := false; ; {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, fmt.Errorf("lock %s: %w", dir, err)
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("另一个 ice-server 正在使用 %s", dir)
		}
		if !logged {
			log.Info("waiting for the previous server to exit", "dir", dir)
			logged = true
		}
		time.Sleep(200 * time.Millisecond)
	}
}
