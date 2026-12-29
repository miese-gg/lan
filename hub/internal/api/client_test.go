package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/store"
)

// builtIn is a folder with a client for Linux, as a hub image contains it.
func builtIn(t *testing.T, version string) (folder string, archive []byte) {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	content := []byte("client " + version)
	writer := tar.NewWriter(zipped)
	if err := writer.WriteHeader(&tar.Header{Name: "miesegg", Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(writer.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	folder = t.TempDir()
	if err := errors.Join(os.WriteFile(filepath.Join(folder, "VERSION"), []byte(version), 0o600),
		os.WriteFile(filepath.Join(folder, "linux.tar.gz"), out.Bytes(), 0o600)); err != nil {
		t.Fatal(err)
	}
	return folder, out.Bytes()
}

// TestClientDownload follows the client from the hub's start to someone without an account.
func TestClientDownload(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	handler := newHandler(hub.server)
	mia := newSigner(1)
	mia.nonces = true
	const game = "/api/v1/games/@miese-client"
	get := func(target string, headers ...string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", target, nil)
		for index := 0; index < len(headers); index += 2 {
			request.Header.Set(headers[index], headers[index+1])
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	publish := func(version string) []byte {
		t.Helper()
		folder, archive := builtIn(t, version)
		if published, err := hub.store.PublishBuiltIn(t.Context(), folder, NewID("release"), now); err != nil || published != version {
			t.Fatal(published, err)
		}
		return archive
	}
	name := func() string { return get("/download/linux").Header().Get("Content-Disposition") }

	// The first admin needs the client before anyone has an account.
	content := publish("0.1.0")
	response := get("/download/linux")
	header := response.Header()
	if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), content) || header.Get("Content-Type") != "application/gzip" ||
		header.Get("Content-Disposition") != `attachment; filename="miesegg-0.1.0-linux.tar.gz"` {
		t.Errorf("download: %d %v", response.Code, header)
	}
	if part := get("/download/linux", "Range", "bytes=6-11"); part.Code != 206 || !bytes.Equal(part.Body.Bytes(), content[6:12]) {
		t.Errorf("range: %d %q", part.Code, part.Body)
	}
	for _, system := range []string{"windows", "macos", "other"} {
		if response := get("/download/" + system); response.Code != 404 {
			t.Errorf("%s: %d", system, response.Code)
		}
	}
	if start := get("/").Body.String(); !strings.Contains(start, `href="/download/linux"`) || strings.Contains(start, `href="/download/windows"`) || !strings.Contains(start, "Version 0.1.0.") {
		t.Errorf("start page:\n%s", start)
	}

	if _, err := hub.store.CreateInvite(t.Context(), store.Host, store.NewInvite{ID: "invite_1", Code: "CODE-0001", Role: "admin", Lifetime: time.Hour}, now); err != nil {
		t.Fatal(err)
	}
	if status, answer := call(t, handler, now, mia, "POST", "/api/v1/auth/register", registration(mia, "CODE-0001", "Mia")); status != 201 {
		t.Fatalf("join: %d %v", status, answer)
	}
	status, entry := call(t, handler, now, mia, "GET", game, nil)
	if owner, exists := entry["owner"]; status != 200 || !exists || owner != nil || entry["title"] != "miese.gg LAN client" {
		t.Errorf("client entry: %d %v", status, entry)
	}
	if status, answer := call(t, handler, now, mia, "GET", "/api/v1/games", nil); status != 200 || len(answer["games"].([]any)) != 0 {
		t.Errorf("the client is listed: %v", answer)
	}
	// Not even an admin may publish it.
	publication := mia.publication(t, "@miese-client", "0.2.0", 2, hashOf(content), len(content))
	if status, answer := call(t, handler, now, mia, "POST", game+"/releases", publication); status != 403 || answer["error"] != "release_ownership_rejected" {
		t.Errorf("an admin published the client: %d %v", status, answer)
	}

	// Members load the signed release like every other one, and an admin can withdraw it.
	publish("0.2.0")
	if !strings.Contains(name(), "miesegg-0.2.0-") {
		t.Errorf("newest: %s", name())
	}
	_, entry = call(t, handler, now, mia, "GET", game, nil)
	latest := entry["latest_release"].(map[string]any)["release_id"].(string)
	if status, release := call(t, handler, now, mia, "GET", "/api/v1/releases/"+latest, nil); status != 200 || release["signer_pubkey"] != hub.store.HubPubkey() {
		t.Errorf("release: %d %v", status, release)
	}
	if status, answer := call(t, handler, now, mia, "POST", "/api/v1/releases/"+latest+"/yank", map[string]any{"reason": "Broken."}); status != 200 {
		t.Errorf("withdraw: %d %v", status, answer)
	}
	if !strings.Contains(name(), "miesegg-0.1.0-") {
		t.Errorf("after the withdrawal: %s", name())
	}
}
