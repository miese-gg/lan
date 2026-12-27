package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/miesegg/hub/internal/config"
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
	for _, args := range [][]string{{}, {"unknown"}, {"serve", "extra"}} {
		if err := run(context.Background(), args); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
