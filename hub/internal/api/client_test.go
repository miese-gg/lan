package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/store"
)

// TestClientDownload follows the client from the first admin to someone without an account.
func TestClientDownload(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	handler := newHandler(hub.server)
	mia, flo := newSigner(1), newSigner(2)
	mia.nonces, flo.nonces = true, true
	const game = "/api/v1/games/@miese-client"
	join := func(as signer, name, role string) string {
		t.Helper()
		if _, err := hub.store.CreateInvite(t.Context(), store.Host, store.NewInvite{ID: "invite_" + name, Code: "CODE-" + name, Role: role, Lifetime: time.Hour}, now); err != nil {
			t.Fatal(err)
		}
		status, answer := call(t, handler, now, as, "POST", "/api/v1/auth/register", registration(as, "CODE-"+name, name))
		if status != 201 {
			t.Fatalf("join: %d %v", status, answer)
		}
		return answer["user_id"].(string)
	}
	get := func(target string, headers ...string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("GET", target, nil)
		for index := 0; index < len(headers); index += 2 {
			request.Header.Set(headers[index], headers[index+1])
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}

	join(flo, "Flora", "member")
	if status, _ := call(t, handler, now, flo, "GET", game, nil); status != 404 {
		t.Errorf("client without an admin: %d", status)
	}
	admin := join(mia, "Mia", "admin")
	if status, answer := call(t, handler, now, mia, "GET", game, nil); status != 200 || answer["title"] != "miese.gg" || answer["owner"].(map[string]any)["user_id"] != admin {
		t.Errorf("client entry: %d %v", status, answer)
	}
	other := newSigner(3)
	other.nonces = true
	join(other, "Otto", "admin")

	content := bytes.Repeat([]byte("client"), 1000)
	hash := hub.upload(admin, content, "application/gzip")
	// Every admin may publish, not only the first one.
	if status, answer := call(t, handler, now, flo, "POST", game+"/releases", flo.publication(t, "@miese-client", "1.0", 1, hash, len(content))); status != 403 {
		t.Errorf("member published the client: %d %v", status, answer)
	}
	status, first := call(t, handler, now, other, "POST", game+"/releases", other.publication(t, "@miese-client", "1.0", 1, hash, len(content)))
	if status != 201 {
		t.Fatalf("publish: %d %v", status, first)
	}

	response := get("/download/linux")
	header := response.Header()
	if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), content) || header.Get("Content-Type") != "application/gzip" ||
		header.Get("Content-Disposition") != `attachment; filename="miesegg-1.0-linux.tar.gz"` {
		t.Errorf("download: %d %v", response.Code, header)
	}
	if part := get("/download/linux", "Range", "bytes=6-11"); part.Code != 206 || part.Body.String() != "client" {
		t.Errorf("range: %d %q", part.Code, part.Body)
	}
	for _, system := range []string{"windows", "macos", "other"} {
		if response := get("/download/" + system); response.Code != 404 {
			t.Errorf("%s: %d", system, response.Code)
		}
	}
	if start := get("/").Body.String(); !strings.Contains(start, `href="/download/linux"`) || strings.Contains(start, `href="/download/windows"`) || !strings.Contains(start, "Version 1.0.") {
		t.Errorf("start page:\n%s", start)
	}
	if status, answer := call(t, handler, now, flo, "GET", "/api/v1/games", nil); status != 200 || len(answer["games"].([]any)) != 0 {
		t.Errorf("the client is listed: %v", answer)
	}

	// A chosen version and a withdrawn one also decide what new players get.
	call(t, handler, now, mia, "POST", game+"/releases", mia.publication(t, "@miese-client", "1.1", 2, hash, len(content)))
	name := func() string { return get("/download/linux").Header().Get("Content-Disposition") }
	if !strings.Contains(name(), "miesegg-1.1-") {
		t.Errorf("newest: %s", name())
	}
	hub.exec("UPDATE games SET selected_release_id = ? WHERE id = '@miese-client'", first["release_id"])
	if !strings.Contains(name(), "miesegg-1.0-") {
		t.Errorf("selected: %s", name())
	}
	hub.exec("UPDATE games SET selected_release_id = NULL")
	hub.exec("UPDATE releases SET yanked_at = 1, yank_reason = 'x'")
	if response := get("/download/linux"); response.Code != 404 {
		t.Errorf("withdrawn: %d", response.Code)
	}
}
