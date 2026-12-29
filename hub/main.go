// Command hub is the miese.gg LAN hub.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/miese-gg/lan/hub/internal/api"
	"github.com/miese-gg/lan/hub/internal/config"
	"github.com/miese-gg/lan/hub/internal/nickname"
	"github.com/miese-gg/lan/hub/internal/store"
)

// version is replaced in release builds with -ldflags "-X main.version=...".
var version = "0.1.0-dev.0"

const usage = `Usage: hub <command>

Commands:
  serve                     Start the hub
  create-admin <nickname>   Print an invite for a new admin
  kiosk                     Print a new link for the kiosk screen; the previous one stops working
  version                   Print the version
`

const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "hub:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	command, arguments := "", 0
	if len(args) > 0 {
		command = args[0]
	}
	if command == "create-admin" {
		arguments = 1
	}
	if len(args) != 1+arguments {
		return errors.New("unexpected arguments\n\n" + usage)
	}
	switch command {
	case "create-admin":
		cfg, err := config.Load(os.Getenv)
		if err != nil {
			return err
		}
		return createAdmin(ctx, cfg, args[1], out)
	case "kiosk":
		cfg, err := config.Load(os.Getenv)
		if err != nil {
			return err
		}
		return createKioskLink(ctx, cfg, out)
	case "serve":
		cfg, err := config.Load(os.Getenv)
		if err != nil {
			return err
		}
		listener, err := net.Listen("tcp", cfg.Listen)
		if err != nil {
			return err
		}
		return serve(ctx, cfg, listener, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}
}

// openExisting opens the data of a hub that has been started before, and returns its folder.
// Creating data here would print a code that no running hub knows.
func openExisting(ctx context.Context, cfg config.Config) (*store.Store, string, error) {
	folder, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, "", err
	}
	if _, err := os.Stat(filepath.Join(folder, "hub.db")); errors.Is(err, fs.ErrNotExist) {
		return nil, "", fmt.Errorf("there is no hub in %s. Start the hub first, or set MIESE_DATA_DIR to the same folder as the running hub", folder)
	}
	db, err := store.Open(ctx, folder)
	return db, folder, err
}

// createAdmin prints a one-time admin invite. It works while the hub is running. The nickname
// only labels the output; the new admin registers normally with a key of their own.
func createAdmin(ctx context.Context, cfg config.Config, name string, out io.Writer) error {
	if !nickname.Valid(name) {
		return errors.New("a nickname has 1 to 32 characters without spaces, @, or slashes")
	}
	db, folder, err := openExisting(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	invite, err := db.CreateInvite(ctx, store.Host, store.NewInvite{
		ID: api.NewID("invite"), Code: api.NewInviteCode(), Role: "admin", Lifetime: api.DefaultInviteLifetime,
	}, time.Now())
	if err != nil {
		return err
	}
	link := "miesegg://join?" + url.Values{"hub": {cfg.PublicURL}, "code": {invite.Code}}.Encode()
	_, err = fmt.Fprintf(out, "Admin invite for %s. It works once and expires in 24 hours.\n\n  Code: %s\n  Link: %s\n\nIt belongs to the hub with its data in %s.\n", name, invite.Code, link, folder)
	return err
}

// createKioskLink prints the secret link for the kiosk screen. It works while the hub is running.
func createKioskLink(ctx context.Context, cfg config.Config, out io.Writer) error {
	db, folder, err := openExisting(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	key := rand.Text()
	if err := db.SetKioskKey(ctx, key); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Kiosk screen. Whoever has this link can see invite codes. Earlier links no longer work.\n\n  %s/kiosk?key=%s\n\nIt belongs to the hub with its data in %s.\n", cfg.PublicURL, key, folder)
	return err
}

// cleanUp removes abandoned uploads and unused files at the start and then every hour.
func cleanUp(ctx context.Context, db *store.Store, log *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		uploads, uploadErr := db.ExpireUploads(ctx, time.Now())
		files, fileErr := db.DeleteUnusedArtifacts(ctx, time.Now())
		if err := errors.Join(uploadErr, fileErr); err != nil && ctx.Err() == nil {
			log.Error("cleanup failed", "error", err)
		}
		if uploads+files > 0 {
			log.Info("cleaned up", "expired_uploads", uploads, "unused_files", files)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// serve runs until ctx is cancelled, then lets running requests finish. It closes listener.
func serve(ctx context.Context, cfg config.Config, listener net.Listener, log *slog.Logger) error {
	defer listener.Close()
	db, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	// Without its client, the hub is still useful, so a problem with it stops nothing.
	if client, err := db.PublishBuiltIn(ctx, cfg.ClientDir, api.NewID("release"), time.Now()); err != nil {
		log.Error("the built-in client was not published", "folder", cfg.ClientDir, "error", err)
	} else if client != "" {
		log.Info("published the built-in client", "version", client)
	}

	server := &http.Server{
		Handler:           api.New(cfg, db, version, log),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		// No overall read or write timeout: game transfers can take a long time.
	}
	cleanup, stopCleanup := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); cleanUp(cleanup, db, log) }()
	defer func() { stopCleanup(); <-cleanupDone }()

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	log.Info("hub started", "version", version, "listen", listener.Addr().String(), "public_url", cfg.PublicURL)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("hub stopping")
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		log.Warn("closing unfinished requests", "error", err)
		return server.Close()
	}
	return nil
}
