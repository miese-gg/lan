package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/miesegg/hub/internal/config"
)

// fakeStore has no users; tests that sign in use a real database.
type fakeStore struct {
	Store
	err error
}

func (f fakeStore) Ready(context.Context) error { return f.err }

func request(t *testing.T, store Store, method, target string) (*httptest.ResponseRecorder, map[string]any, string) {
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
	response, body, _ := request(t, fakeStore{}, "GET", "/api/meta")
	want := map[string]any{
		"hub_version":          "1.2.3",
		"protocol_versions":    []any{"1.0"},
		"canonical_public_url": "http://lanbox.local:8080",
		"server_time":          "2026-12-27T12:00:00Z",
		"mumble_url":           "lanbox.local:64738",
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(body, want) {
		t.Errorf("got %d %v, want %v", response.Code, body, want)
	}
}

func TestMetaWithoutDatabase(t *testing.T) {
	response, body, _ := request(t, fakeStore{err: errors.New("disk is gone")}, "GET", "/api/meta")
	if response.Code != http.StatusServiceUnavailable || body["error"] != "hub_unavailable" || len(body) != 1 {
		t.Errorf("got %d %v", response.Code, body)
	}
}

func TestUnknownRoutes(t *testing.T) {
	for _, target := range []string{"/", "/api/meta/", "/api/v1/unknown"} {
		if response, body, _ := request(t, fakeStore{}, "GET", target); response.Code != http.StatusNotFound || body["error"] != "not_found" {
			t.Errorf("%s: got %d %v", target, response.Code, body)
		}
	}
}

func TestLogHasNoQuery(t *testing.T) {
	_, _, logs := request(t, fakeStore{}, "GET", "/api/v1/unknown?code=secret")
	if !strings.Contains(logs, "path=/api/v1/unknown") || !strings.Contains(logs, "status=404") || strings.Contains(logs, "secret") {
		t.Errorf("unexpected log: %s", logs)
	}
}
