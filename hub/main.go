// Command hub is the miese.gg LAN hub.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/miesegg/hub/internal/api"
	"github.com/miesegg/hub/internal/config"
	"github.com/miesegg/hub/internal/store"
)

// version is replaced in release builds with -ldflags "-X main.version=...".
var version = "0.1.0-dev.0"

const usage = `Usage: hub <command>

Commands:
  serve     Start the hub
  version   Print the version
`

const shutdownTimeout = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hub:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("expected one command\n\n" + usage)
	}
	switch args[0] {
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
		fmt.Println(version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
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

	server := &http.Server{
		Handler:           api.New(cfg, db, version, log),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		// No overall read or write timeout: game transfers can take a long time.
	}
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
