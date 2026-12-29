package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/config"
	"github.com/miese-gg/lan/hub/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	opened, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.Close() })
	return opened
}

func request(t *testing.T, store *store.Store, method, target string) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()
	var logs bytes.Buffer
	handler := newHandler(&server{
		config:  config.Config{PublicURL: "http://lanbox.local:8080", MumbleURL: "lanbox.local:64738"},
		store:   store,
		version: "1.2.3",
		log:     slog.New(slog.NewTextHandler(&logs, nil)),
		now:     func() time.Time { return time.Date(2026, 12, 27, 13, 0, 0, 0, time.FixedZone("CET", 3600)) },
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, target, nil))
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %q", response.Body)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type is %q", got)
	}
	return response, body, logs.String()
}

func TestMeta(t *testing.T) {
	store := openStore(t)
	response, body, _ := request(t, store, "GET", "/api/meta")
	want := map[string]any{
		"hub_version":          "1.2.3",
		"protocol_versions":    []any{"1.0"},
		"canonical_public_url": "http://lanbox.local:8080",
		"server_time":          "2026-12-27T12:00:00Z",
		"mumble_url":           "lanbox.local:64738",
		"hub_pubkey":           store.HubPubkey(),
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(body, want) {
		t.Errorf("got %d %v, want %v", response.Code, body, want)
	}
}

func TestMetaWithoutDatabase(t *testing.T) {
	broken := openStore(t)
	broken.Close()
	response, body, _ := request(t, broken, "GET", "/api/meta")
	if response.Code != http.StatusServiceUnavailable || body["error"] != "hub_unavailable" || len(body) != 1 {
		t.Errorf("got %d %v", response.Code, body)
	}
}

func TestUnknownRoutes(t *testing.T) {
	for _, target := range []string{"/api/meta/", "/api/v1/unknown"} {
		if response, body, _ := request(t, openStore(t), "GET", target); response.Code != http.StatusNotFound || body["error"] != "not_found" {
			t.Errorf("%s: got %d %v", target, response.Code, body)
		}
	}
}

func TestLogHasNoQuery(t *testing.T) {
	_, _, logs := request(t, openStore(t), "GET", "/api/v1/unknown?code=secret")
	if !strings.Contains(logs, "path=/api/v1/unknown") || !strings.Contains(logs, "status=404") || strings.Contains(logs, "secret") {
		t.Errorf("unexpected log: %s", logs)
	}
}
