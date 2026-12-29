package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/config"
	"github.com/miese-gg/lan/hub/internal/store"
)

func TestServeAndStop(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := "http://" + listener.Addr().String()
	cfg := config.Config{PublicURL: address, MumbleURL: "127.0.0.1:64738", DataDir: t.TempDir()}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, cfg, listener, slog.New(slog.NewTextHandler(io.Discard, nil))) }()

	client := http.Client{Timeout: 10 * time.Second}
	response, err := client.Get(address + "/api/meta")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || body["canonical_public_url"] != address || body["hub_version"] != version {
		t.Errorf("got %d %v", response.StatusCode, body)
	}

	stop()
	select {
	case err := <-stopped:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(shutdownTimeout + 5*time.Second):
		t.Fatal("hub did not stop")
	}
}

func TestInvalidCommands(t *testing.T) {
	for _, args := range [][]string{{}, {"unknown"}, {"serve", "extra"}, {"create-admin"}, {"create-admin", "a", "b"}} {
		if err := run(context.Background(), args, io.Discard); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}

func TestCreateAdmin(t *testing.T) {
	cfg := config.Config{PublicURL: "http://lanbox.local:8080", DataDir: t.TempDir()}
	var out bytes.Buffer
	// Without a hub, the commands must not create data that no running hub uses.
	if createAdmin(t.Context(), cfg, "Mia", &out) == nil || createKioskLink(t.Context(), cfg, &out) == nil || out.Len() > 0 {
		t.Errorf("without a hub: %s", &out)
	}
	if files, err := os.ReadDir(cfg.DataDir); err != nil || len(files) > 0 {
		t.Errorf("created %v, %v", files, err)
	}
	hub, err := store.Open(t.Context(), cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	if err := createKioskLink(t.Context(), cfg, &out); err != nil {
		t.Fatal(err)
	}
	key := regexp.MustCompile(`/kiosk\?key=(\S+)\n`).FindStringSubmatch(out.String())
	if key == nil || !strings.Contains(out.String(), cfg.DataDir) {
		t.Fatalf("unexpected output:\n%s", &out)
	}
	if valid, err := hub.IsKioskKey(t.Context(), key[1]); err != nil || !valid {
		t.Errorf("the running hub refuses the link: %v", err)
	}
	out.Reset()
	if err := createAdmin(t.Context(), cfg, "Mia", &out); err != nil {
		t.Fatal(err)
	}
	pattern := `^Admin invite for Mia\..*\n\n  Code: ([0-9A-Z-]{14})\n  Link: (.*)\n\nIt belongs .*\n$`
	match := regexp.MustCompile(pattern).FindStringSubmatch(out.String())
	if match == nil {
		t.Fatalf("unexpected output:\n%s", &out)
	}
	link, err := url.Parse(match[2])
	if err != nil || link.Scheme != "miesegg" || link.Host != "join" || link.Query().Get("hub") != cfg.PublicURL || link.Query().Get("code") != match[1] {
		t.Errorf("link %v, %v", link, err)
	}
	if err := createAdmin(t.Context(), cfg, "not valid", io.Discard); err == nil {
		t.Error("invalid nickname was accepted")
	}
}
