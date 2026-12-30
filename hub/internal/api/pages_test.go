package api

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPages(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	hub.version = "1.2.3"
	handler := newHandler(hub.server)
	get := func(target string, status int) string {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", target, nil))
		if response.Code != status {
			t.Errorf("%s: got %d, want %d", target, response.Code, status)
		}
		return response.Body.String()
	}
	codes := regexp.MustCompile(`[0-9A-Z]{4}-[0-9A-Z]{4}-[0-9A-Z]{4}`)

	hub.addUser(newSigner(1).pubkey())
	hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('kart', '<b>Kart</b>', '', '[]', 'user_flo_1234', 1), ('gone', 'Gone', '', '[]', 'user_flo_1234', 1)")
	hub.exec("UPDATE games SET yanked_at = 1, yank_reason = 'x' WHERE id = 'gone'")
	for _, r := range []struct {
		id, game string
		seq      int
		yanked   any
		reason   any
	}{{"r1", "kart", 1, nil, nil}, {"r2", "kart", 2, nil, nil}, {"r3", "kart", 3, 5, "broken"}, {"r4", "gone", 1, nil, nil}} {
		hub.exec("INSERT INTO releases VALUES (?, ?, ?, ?, '', '', '', '[]', ?, ?, ?)", r.id, r.game, "v"+r.id, r.seq, r.seq, r.yanked, r.reason)
	}

	start := get("/", 200)
	if !strings.Contains(start, "lanbox.local:8080") || codes.MatchString(start) || strings.Contains(start, "Kart") {
		t.Errorf("start page:\n%s", start)
	}
	for _, want := range []string{"Hub version 1.2.3.", "https://github.com/miese-gg/lan", "/assets/licenses.txt"} {
		if !strings.Contains(start, want) {
			t.Errorf("start page has no link to %s", want)
		}
	}
	if licenses := get("/assets/licenses.txt", 200); !strings.Contains(licenses, "GNU AFFERO") || !strings.Contains(licenses, "modernc.org/sqlite") {
		t.Error("licenses are incomplete")
	}
	for _, target := range []string{"/kiosk", "/kiosk?key=", "/kiosk?key=wrong"} {
		if refused := get(target, 403); codes.MatchString(refused) {
			t.Errorf("%s shows a code", target)
		}
	}
	if err := hub.store.SetKioskKey(t.Context(), "secret"); err != nil {
		t.Fatal(err)
	}
	screen := get("/kiosk?key=secret", 200)
	code := codes.FindString(screen)
	for _, want := range []string{"lanbox.local:8080", "&lt;b&gt;Kart&lt;/b&gt;", "vr2 by Flo", "<b>1</b> member<", "<b>1</b> game<", "Version 1.2.3<"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen has no %s:\n%s", want, screen)
		}
	}
	if code == "" || strings.Contains(screen, "Gone") || strings.Contains(screen, "vr3") || strings.Contains(screen, "secret") {
		t.Errorf("screen:\n%s", screen)
	}
	if again := get("/kiosk?key=secret", 200); again != screen {
		t.Error("the screen changed without a reason")
	}

	// The code really lets someone in, and then the next one appears.
	if status, answer := call(t, handler, now, newSigner(2), "POST", "/api/v1/auth/register", registration(newSigner(2), code, "Anni")); status != 201 || answer["role"] != "member" {
		t.Fatalf("join: %d %v", status, answer)
	}
	if next := codes.FindString(get("/kiosk?key=secret", 200)); next == "" || next == code {
		t.Errorf("next code %q after %q", next, code)
	}

	get("/download/windows", 404)
	if !strings.Contains(start, "Ask the host") || !strings.Contains(start, "WebView2Loader.dll must stay next to miesegg.exe") {
		t.Errorf("start page:\n%s", start)
	}

	for _, file := range []string{"style.css", "kiosk.js", "logo.svg", "icon.svg", "jetbrains-mono.woff2", "JetBrainsMono-OFL.txt"} {
		get("/assets/"+file, 200)
	}
	get("/assets/", 404)
	get("/assets/..%2fkiosk.html", 400)
	get("/other", 404)

	hub.exec("DROP TABLE kiosk")
	get("/kiosk?key=secret", 503)
}
