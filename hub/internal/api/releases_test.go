package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"

	"github.com/miese-gg/lan/hub/internal/store"
)

func TestSharedReleaseRequests(t *testing.T) {
	var control struct {
		Requests []struct {
			Schema, Name string
			Valid        bool
			Request      json.RawMessage
		}
	}
	readVectors(t, "release-control-v1.json", &control)
	for _, test := range control.Requests {
		_, ok := parseYank(test.Request)
		if test.Schema == "ChooseVersionRequest" {
			_, _, ok = parseVersionChoice(test.Request)
		}
		if ok != test.Valid {
			t.Errorf("%s: want %t", test.Name, test.Valid)
		}
	}
	var publication struct {
		Cases []struct {
			Name    string
			Valid   bool
			Request json.RawMessage
		}
	}
	readVectors(t, "release-publication-v1.json", &publication)
	for _, test := range publication.Cases {
		if _, _, ok := parsePublication(test.Request); ok != test.Valid {
			t.Errorf("%s: want %t", test.Name, test.Valid)
		}
	}
	if len(control.Requests) == 0 || len(publication.Cases) == 0 {
		t.Error("no cases")
	}
}

// TestSharedPublicationVectors sends every case as a real signed request.
func TestSharedPublicationVectors(t *testing.T) {
	var file struct {
		Fixtures struct {
			Keys map[string]struct {
				UserID string `json:"user_id"`
				Role   string
			}
			Games map[string]struct {
				Owner  *string `json:"owner_user_id"`
				Yanked bool
			}
			Artifacts map[string]struct {
				Size   int64
				Pieces []string `json:"piece_sha256"`
			}
		}
		Cases []struct {
			Name       string
			Operations []struct {
				Action    string
				GameID    string `json:"path_game_id"`
				ReleaseID string `json:"release_id"`
				Pubkey    string `json:"auth_pubkey"`
				KeyStatus string `json:"auth_key_status"`
				CommitOK  *bool  `json:"commit_ok"`
				Request   map[string]string
			}
			Expected []struct {
				Status    int
				Reason    string
				ReleaseID string `json:"release_id"`
				Seq       any    `json:"version_seq"`
				Next      any    `json:"expected_version_seq"`
			}
			Final struct {
				Count    int `json:"release_count"`
				Links    int `json:"artifact_links"`
				Versions []string
			}
		}
	}
	readVectors(t, "release-publication-state-v1.json", &file)
	codes := map[string]string{
		"auth_revoked": "authentication_required", "signer_mismatch": "release_ownership_rejected", "ownership_rejected": "release_ownership_rejected",
		"game_not_found": "game_not_found", "release_not_found": "release_not_found", "sequence_conflict": "release_sequence_conflict",
		"version_conflict": "release_version_conflict", "game_mismatch": "release_game_mismatch", "game_yanked": "release_state_rejected",
		"noncanonical_manifest": "release_noncanonical_manifest", "invalid_manifest": "release_manifest_invalid",
		"invalid_signature": "release_signature_invalid", "artifacts_missing": "release_artifacts_missing", "artifacts_mismatch": "release_artifacts_mismatch",
		"commit_failed": "release_unavailable",
	}
	signers := map[string]signer{}
	for _, seed := range []byte{0x11, 0x22} {
		signers[newSigner(seed).pubkey()] = newSigner(seed)
	}
	for _, test := range file.Cases {
		t.Run(test.Name, func(t *testing.T) {
			now := time.Unix(1_800_000_000, 0)
			hub := newTestHub(t, now)
			hub.now = func() time.Time { return now }
			handler := newHandler(hub.server)
			for pubkey, key := range file.Fixtures.Keys {
				hub.exec("INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", key.UserID, key.UserID, key.UserID, key.Role)
				hub.exec("INSERT INTO user_keys VALUES (?, ?, 1, NULL, 'registration', NULL, NULL)", pubkey, key.UserID)
			}
			hub.exec("DELETE FROM games") // The cases bring their own entry for the client.
			for id, g := range file.Fixtures.Games {
				var at, reason any
				if g.Yanked {
					at, reason = 5, "broken"
				}
				hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at, yanked_at, yank_reason) VALUES (?, 'Game', '', '[]', ?, 1, ?, ?)", id, g.Owner, at, reason)
			}
			for hash, a := range file.Fixtures.Artifacts {
				pieces, err := json.Marshal(a.Pieces)
				if err != nil {
					t.Fatal(err)
				}
				hub.exec("INSERT INTO artifacts VALUES (?, ?, 'f', 'a/b', ?, 1, 1)", hash, a.Size, string(pieces))
			}
			ids := map[string]string{"release-missing": "release_missing_1"}
			for index, o := range test.Operations {
				now = now.Add(time.Second) // so that a repeated request is not a replay
				want := test.Expected[index]
				if o.Action == "get" {
					status, answer := call(t, handler, now, signers[anyKey(signers)], "GET", "/api/v1/releases/"+ids[o.ReleaseID], nil)
					if status != want.Status || status == 200 && (answer["release_id"] != ids[want.ReleaseID] || answer["version_seq"] != want.Seq) {
						t.Errorf("lookup: got %d %v", status, answer)
					}
					continue
				}
				if o.KeyStatus == "revoked" {
					hub.exec("UPDATE user_keys SET revoked_at = 2 WHERE pubkey = ?", o.Pubkey)
				}
				if !*o.CommitOK {
					hub.exec("CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
				}
				status, answer := call(t, handler, now, signers[o.Pubkey], "POST", "/api/v1/games/"+o.GameID+"/releases", o.Request)
				if !*o.CommitOK {
					hub.exec("DROP TRIGGER broken")
				}
				if status != want.Status {
					t.Fatalf("operation %d: got %d %v, want %d %s", index+1, status, answer, want.Status, want.Reason)
				}
				if want.Reason != "ok" {
					if answer["error"] != codes[want.Reason] || answer["expected_version_seq"] != want.Next {
						t.Errorf("operation %d: got %v, want %s, next %v", index+1, answer, codes[want.Reason], want.Next)
					}
					continue
				}
				id := answer["release_id"].(string)
				if known, exists := ids[want.ReleaseID]; exists && known != id {
					t.Errorf("operation %d: a second release was created", index+1)
				}
				ids[want.ReleaseID] = id
				if answer["version_seq"] != want.Seq || answer["manifest_json"] != o.Request["manifest_json"] || answer["manifest_sig"] != o.Request["manifest_sig"] || len(answer) != 10 {
					t.Errorf("operation %d: %v", index+1, answer)
				}
			}
			var count, links, entries int
			if err := hub.db.QueryRow("SELECT (SELECT count(*) FROM releases), (SELECT count(*) FROM release_artifacts), (SELECT count(*) FROM audit_log)").Scan(&count, &links, &entries); err != nil {
				t.Fatal(err)
			}
			if count != test.Final.Count || links != test.Final.Links || entries != count {
				t.Errorf("%d releases, %d links, %d audit entries; want %+v", count, links, entries, test.Final)
			}
		})
	}
	if len(file.Cases) == 0 {
		t.Error("no cases")
	}
}

func anyKey(signers map[string]signer) string {
	for key := range signers {
		return key
	}
	return ""
}

// publication signs a manifest for one Linux file, or for an archive if it is the client.
func (s signer) publication(t *testing.T, gameID, version string, seq int, hash string, size int) map[string]string {
	t.Helper()
	format := "raw"
	if gameID == store.ClientGameID {
		format = "tar.gz"
	}
	text := fmt.Sprintf(`{"artifacts":[{"arch":"x86_64","filename":"game","files":[{"executable":true,"path":"game","sha256":"%[1]s","size":%[2]d}],"format":"%[7]s",`+
		`"launch":{"args":[],"path":"game","working_dir":"."},"os":"linux","piece_sha256":["%[1]s"],"sha256":"%[1]s","size":%[2]d}],"changelog_md":"",`+
		`"created_at":"2027-01-15T08:00:00Z","game_id":"%[3]s","manifest_version":1,"signer_pubkey":"%[4]s","version":"%[5]s","version_seq":%[6]d}`,
		hash, size, gameID, s.pubkey(), version, seq, format)
	digest := sha256.Sum256([]byte("miese.gg/release-manifest/v1\x00" + text))
	signature, err := schnorr.Sign(s.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"manifest_json": text, "manifest_sig": hex.EncodeToString(signature.Serialize())}
}

func TestPublishWithdrawAndChoose(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo, anni := newTestHub(t, now), newSigner(1), newSigner(2)
	hub.now = func() time.Time { return now }
	handler := newHandler(hub.server)
	hub.addUser(flo.pubkey())
	hub.exec("INSERT INTO users VALUES ('user_anni_1234', 'Anni', 'anni', 'admin', 'x', 1, NULL)")
	hub.exec("INSERT INTO user_keys VALUES (?, 'user_anni_1234', 1, NULL, 'registration', NULL, NULL)", anni.pubkey())
	do := func(want int, as signer, method, target string, body any) map[string]any {
		t.Helper()
		now = now.Add(time.Second)
		status, answer := call(t, handler, now, as, method, target, body)
		if status != want {
			t.Fatalf("%s %s: got %d %v, want %d", method, target, status, answer, want)
		}
		return answer
	}
	const quake, version = "/api/v1/games/quake", "/api/v1/admin/games/quake/version"
	do(201, flo, "POST", "/api/v1/games", map[string]any{"game_id": "quake", "title": "Quake", "description_md": "", "tags": []string{}})
	ids := []string{}
	for seq := 1; seq <= 2; seq++ {
		data := []byte(fmt.Sprint("game ", seq))
		hash := hub.upload("user_flo_1234", data, "application/octet-stream")
		ids = append(ids, do(201, flo, "POST", quake+"/releases", flo.publication(t, "quake", fmt.Sprint("1.", seq), seq, hash, len(data)))["release_id"].(string))
	}
	game := do(200, anni, "GET", quake, nil)
	latest := game["latest_release"].(map[string]any)
	if latest["release_id"] != ids[1] || latest["version"] != "1.2" || game["next_version_seq"] != 3.0 || fmt.Sprint(latest["targets"]) != "[map[arch:x86_64 os:linux size:6]]" {
		t.Errorf("game %v", game)
	}

	// Files of a release stay, even if nobody uploads or confirms them again.
	if count, err := hub.store.DeleteUnusedArtifacts(t.Context(), now.Add(1000*time.Hour)); err != nil || count != 0 {
		t.Errorf("deleted %d files, %v", count, err)
	}

	do(403, flo, "PUT", version, map[string]any{"release_id": ids[0], "required": true})
	game = do(200, anni, "PUT", version, map[string]any{"release_id": ids[0], "required": true})
	if game["version_rule"] != "required" || game["selected_release"].(map[string]any)["release_id"] != ids[0] {
		t.Errorf("choice %v", game)
	}
	game = do(200, flo, "POST", "/api/v1/releases/"+ids[0]+"/yank", map[string]any{"reason": "Crashes."})
	yanked := game["yanked_releases"].([]any)[0].(map[string]any)
	if game["version_rule"] != "newest" || game["selected_release"] != nil || yanked["yank_reason"] != "Crashes." || yanked["release_id"] != ids[0] {
		t.Errorf("after withdrawal %v", game)
	}
	if release := do(200, anni, "GET", "/api/v1/releases/"+ids[0], nil); release["yank_reason"] != "Crashes." || release["yanked_at"] == nil || !strings.Contains(release["manifest_json"].(string), `"1.1"`) {
		t.Errorf("withdrawn release %v", release)
	}
	do(409, anni, "PUT", version, map[string]any{"release_id": ids[0], "required": false})
	do(403, flo, "DELETE", "/api/v1/releases/"+ids[0]+"/yank", nil)
	do(200, anni, "DELETE", "/api/v1/releases/"+ids[0]+"/yank", nil)
	do(403, flo, "POST", quake+"/yank", map[string]any{"reason": "x"})
	do(400, anni, "POST", quake+"/yank", map[string]any{"reason": " "})
	do(200, anni, "POST", quake+"/yank", map[string]any{"reason": "Wrong license."})
	if list := do(200, flo, "GET", "/api/v1/games", nil); len(list["games"].([]any)) != 0 {
		t.Errorf("withdrawn game is listed: %v", list)
	}
	do(200, anni, "DELETE", quake+"/yank", nil)
	do(404, anni, "PUT", version, map[string]any{"release_id": "release_missing", "required": false})
	do(400, anni, "GET", "/api/v1/releases/short", nil)
}

func TestVersionHistory(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	handler := newHandler(hub.server)
	const target = "/api/v1/games/quake-iii/releases"
	hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('quake-iii', 'Quake', '', '[]', 'user_flo_1234', 1)")
	hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('empty', 'Empty', '', '[]', 'user_flo_1234', 1)")
	for seq := 1; seq <= 5; seq++ {
		hub.exec("INSERT INTO releases VALUES (?, 'quake-iii', ?, ?, '', ?, '', '[]', 1800000000000, NULL, NULL)",
			fmt.Sprint("release_", seq), fmt.Sprint("1.", seq), seq, fmt.Sprintf(`{"changelog_md":"- \"ü\" %d"}`, seq))
	}
	hub.exec("UPDATE releases SET yanked_at = 1, yank_reason = 'broken' WHERE version_seq = 4")
	for query, want := range map[string]string{
		"":                  "[5 3 2 1] <nil>",
		"?limit=2":          "[5 3] 3",
		"?limit=2&before=3": "[2 1] <nil>",
		"?before=1":         "[] <nil>",
		"?later=x":          "[5 3 2 1] <nil>",
	} {
		status, answer := call(t, handler, now, flo, "GET", target+query, nil)
		seqs := []any{}
		for _, entry := range answer["releases"].([]any) {
			release := entry.(map[string]any)
			seq := release["version_seq"]
			seqs = append(seqs, seq)
			if len(release) != 5 || release["changelog_md"] != fmt.Sprintf(`- "ü" %v`, seq) || release["version"] != fmt.Sprint("1.", seq) ||
				release["release_id"] != fmt.Sprint("release_", seq) || release["published_at"] != "2027-01-15T08:00:00Z" {
				t.Errorf("%q: %v", query, release)
			}
		}
		if got := fmt.Sprint(seqs, answer["next_before"]); status != 200 || got != want {
			t.Errorf("%q: got %d %s, want %s", query, status, got, want)
		}
	}
	for bad, want := range map[string]int{
		target + "?limit=0": 400, target + "?limit=51": 400, target + "?before=0": 400, target + "?before=x": 400, target + "?limit=1&limit=2": 400,
		"/api/v1/games/empty/releases": 200, "/api/v1/games/missing/releases": 404, "/api/v1/games/Bad/releases": 400,
	} {
		if status, answer := call(t, handler, now, flo, "GET", bad, nil); status != want {
			t.Errorf("%s: got %d %v, want %d", bad, status, answer, want)
		}
	}
	if status, _ := call(t, handler, now, newSigner(2), "GET", target, nil); status != 401 {
		t.Errorf("stranger: got %d", status)
	}
}

func TestSimultaneousPublication(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('quake', 'Quake', '', '[]', 'user_flo_1234', 1)")
	hash := hub.upload("user_flo_1234", []byte("game"), "a/b")
	handler := newHandler(hub.server)
	statuses := make([]int, 6)
	var group sync.WaitGroup
	for index := range statuses {
		body := flo.publication(t, "quake", fmt.Sprint("1.", index), 1, hash, 4)
		group.Go(func() { statuses[index], _ = call(t, handler, now, flo, "POST", "/api/v1/games/quake/releases", body) })
	}
	group.Wait()
	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusConflict] != 5 {
		t.Errorf("statuses %v", statuses)
	}
}

func TestReplacedKeyCannotPublish(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('quake', 'Quake', '', '[]', 'user_flo_1234', 1)")
	// Signed in just before the key was replaced.
	hub.exec("UPDATE user_keys SET revoked_at = 2")
	publication := store.Publication{ReleaseID: "release_1"}
	publication.Manifest.GameID, publication.Manifest.SignerPubkey = "quake", flo.pubkey()
	if _, _, _, err := hub.store.Publish(t.Context(), store.User{ID: "user_flo_1234"}, "quake", publication, now); !errors.Is(err, store.ErrKeyNotActive) {
		t.Errorf("got %v", err)
	}
}

func TestStrangersCannotSendLargeBodies(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, stranger := newTestHub(t, now), newSigner(9)
	const target = "/api/v1/games/quake/releases"
	body := bytes.NewReader(make([]byte, 1<<20))
	request, err := http.NewRequest("POST", target, body)
	if err != nil {
		t.Fatal(err)
	}
	request.RequestURI = target
	request.Header.Set("Authorization", stranger.authorize(t, now, "POST", publicURL+target, make([]byte, 1<<20)))
	if _, _, err := hub.authenticateTarget(request); !errors.Is(err, store.ErrKeyNotActive) || body.Len() != 1<<20 {
		t.Errorf("got %v after reading %d bytes", err, 1<<20-body.Len())
	}
}
