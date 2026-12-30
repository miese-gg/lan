package api

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/manifest"
	"github.com/miese-gg/lan/hub/internal/store"
)

// clientArchive is a small client for one system.
func clientArchive(t *testing.T, system, version string) []byte {
	t.Helper()
	var out bytes.Buffer
	if system == "windows" {
		archive := zip.NewWriter(&out)
		file, err := archive.Create("miesegg.exe")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("client " + version)); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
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
	return out.Bytes()
}

// builtIn is a folder with a client for Linux, as a hub image contains it.
func builtIn(t *testing.T, version string) (folder string, archive []byte) {
	t.Helper()
	archive = clientArchive(t, "linux", version)
	folder = t.TempDir()
	if err := errors.Join(os.WriteFile(filepath.Join(folder, "VERSION"), []byte(version), 0o600),
		os.WriteFile(filepath.Join(folder, "linux.tar.gz"), archive, 0o600)); err != nil {
		t.Fatal(err)
	}
	return folder, archive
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

func TestSharedClientUploads(t *testing.T) {
	var file struct {
		Requests []struct {
			Name    string
			Valid   bool
			Request json.RawMessage
		} `json:"upload_requests"`
		Uploads []struct {
			Name     string
			Releases []struct {
				Version string
				Seq     int64 `json:"version_seq"`
				Yanked  bool
			}
			Requests []struct {
				Version, Role string
				CommitOK      bool `json:"commit_ok"`
				Archives      map[string]string
			}
			Expected []struct {
				Status int
				Error  *string
				Seq    *float64 `json:"published_seq"`
			}
			Final struct {
				Offered *string `json:"offered_version"`
				Audit   int     `json:"audit_events"`
			}
		}
	}
	readVectors(t, "client-v1.json", &file)
	if len(file.Requests) == 0 || len(file.Uploads) == 0 {
		t.Fatal("no cases")
	}
	for _, test := range file.Requests {
		if _, _, ok := parseClientRequest(test.Request); ok != test.Valid {
			t.Errorf("%s: got %t", test.Name, ok)
		}
	}
	for _, test := range file.Uploads {
		t.Run(test.Name, func(t *testing.T) {
			now := time.Unix(1_800_000_000, 0)
			hub := newTestHub(t, now)
			handler, signers := newHandler(hub.server), map[string]signer{}
			for index, role := range []string{"admin", "member"} {
				as := newSigner(byte(index + 1))
				as.nonces = true
				signers[role] = as
				hub.exec("INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", "user_"+role+"_1", role, role, role)
				hub.exec("INSERT INTO user_keys VALUES (?, ?, 1, NULL, 'registration', NULL, NULL)", as.pubkey(), "user_"+role+"_1")
			}
			manifestOf := `{"artifacts":[{"arch":"x86_64","filename":"f","files":[{"executable":true,"path":"p","sha256":"` + hashOf(nil) + `","size":1}],"format":"tar.gz","launch":{"args":[],"path":"p","working_dir":"."},"os":"linux","piece_sha256":["` +
				hashOf(nil) + `"],"sha256":"` + hashOf(nil) + `","size":1}],"changelog_md":"","created_at":"2026-12-29T12:00:00Z","game_id":"@miese-client","manifest_version":1,"signer_pubkey":"` + hub.store.HubPubkey() + `","version":"1","version_seq":1}`
			for _, r := range test.Releases {
				var at, reason any
				if r.Yanked {
					at, reason = 5, "broken"
				}
				hub.exec("INSERT INTO releases VALUES (?, '@miese-client', ?, ?, ?, ?, '', '[]', 1, ?, ?)", "release_"+r.Version, r.Version, r.Seq, hub.store.HubPubkey(), manifestOf, at, reason)
			}
			for index, request := range test.Requests {
				want := test.Expected[index]
				hashes := map[string]any{}
				for system, state := range request.Archives {
					content := clientArchive(t, system, request.Version)
					switch state {
					case "damaged":
						content = content[:len(content)/2]
					case "missing":
						hashes[system] = hashOf([]byte("never uploaded"))
						continue
					}
					hashes[system] = hashOf(content)
					if _, err := hub.store.Artifact(t.Context(), hashOf(content)); err != nil {
						hub.upload("user_admin_1", content, "application/octet-stream")
					}
				}
				if !request.CommitOK {
					hub.exec("CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
				}
				status, answer := call(t, handler, now, signers[request.Role], "POST", "/api/v1/admin/client", map[string]any{"version": request.Version, "archives": hashes})
				if !request.CommitOK {
					hub.exec("DROP TRIGGER broken")
				}
				if status != want.Status || want.Error != nil && answer["error"] != *want.Error {
					t.Fatalf("request %d: got %d %v, want %+v", index+1, status, answer, want)
				}
				if want.Seq == nil {
					continue
				}
				latest := answer["latest_release"].(map[string]any)
				if answer["owner"] != nil || latest["version"] != request.Version || latest["version_seq"] != *want.Seq {
					t.Errorf("request %d: %v", index+1, answer)
				}
				_, release := call(t, handler, now, signers["member"], "GET", "/api/v1/releases/"+latest["release_id"].(string), nil)
				if _, err := manifest.Verify(release["manifest_json"].(string), release["manifest_sig"].(string), hub.store.HubPubkey()); err != nil {
					t.Errorf("request %d: %v", index+1, err)
				}
			}
			offered := ""
			files, err := hub.store.Client(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				offered = file.Version
			}
			if want := test.Final.Offered; want == nil && offered != "" || want != nil && offered != *want {
				t.Errorf("offers %q", offered)
			}
			var published, byAdmin int
			if err := hub.db.QueryRow("SELECT count(*), count(CASE WHEN actor_user_id = 'user_admin_1' THEN 1 END) FROM audit_log WHERE action = 'release_publish'").Scan(&published, &byAdmin); err != nil || published != test.Final.Audit || byAdmin != published {
				t.Errorf("%d audit entries, %d by the admin, %v", published, byAdmin, err)
			}
		})
	}
}
