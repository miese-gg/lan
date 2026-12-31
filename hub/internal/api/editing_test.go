package api

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

type editingVectors struct {
	Requests []struct {
		Name    string
		Valid   bool
		Request json.RawMessage
	}
	Pictures map[string]struct {
		MIME  string
		Valid bool
		Hex   string
	}
	Fixtures struct {
		Roles map[string]string
		Games map[string]struct {
			Owner, Title string
			Description  string `json:"description_md"`
			Tags         []string
		}
	}
	Cases []struct {
		Name       string
		Operations []struct {
			Action, Picture, SHA256 string
			UserID                  string `json:"user_id"`
			GameID                  string `json:"game_id"`
			CommitOK                *bool  `json:"commit_ok"`
			Request                 json.RawMessage
		}
		Expected []struct {
			Status int
			Error  string
			Game   map[string]any
		}
		Audit []map[string]any
	}
}

// send signs a request with any body and returns the raw answer.
func send(t *testing.T, handler http.Handler, now time.Time, as signer, method, target, mime string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, target, bytes.NewReader(content))
	request.Header.Set("Authorization", as.authorize(t, now, method, publicURL+target, content))
	if mime != "" {
		request.Header.Set("Content-Type", mime)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestSharedEditingRequestsAndPictures(t *testing.T) {
	var file editingVectors
	readVectors(t, "game-editing-v1.json", &file)
	if len(file.Requests) == 0 || len(file.Pictures) == 0 {
		t.Fatal("no cases")
	}
	for _, test := range file.Requests {
		if _, ok := parseEdit(test.Request); ok != test.Valid {
			t.Errorf("%s: got %t", test.Name, ok)
		}
	}
	for name, picture := range file.Pictures {
		content, err := hex.DecodeString(picture.Hex)
		if err != nil {
			t.Fatal(err)
		}
		if validPicture(picture.MIME, content) != picture.Valid {
			t.Errorf("%s: want %t", name, picture.Valid)
		}
	}
}

func TestSharedEditingCases(t *testing.T) {
	var file editingVectors
	readVectors(t, "game-editing-v1.json", &file)
	if len(file.Cases) == 0 {
		t.Fatal("no cases")
	}
	now := time.Unix(1_800_000_000, 0)
	for _, test := range file.Cases {
		t.Run(test.Name, func(t *testing.T) {
			hub := newTestHub(t, now)
			handler, signers := newHandler(hub.server), map[string]signer{}
			for id, role := range file.Fixtures.Roles {
				as := newSigner(byte(len(signers) + 1))
				as.nonces = true
				signers[id] = as
				hub.exec("INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", id, id, id, role)
				hub.exec("INSERT INTO user_keys VALUES (?, ?, 1, NULL, 'registration', NULL, NULL)", as.pubkey(), id)
			}
			for id, g := range file.Fixtures.Games {
				tags, err := json.Marshal(g.Tags)
				if err != nil {
					t.Fatal(err)
				}
				hub.exec("INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES (?, ?, ?, ?, ?, 1)",
					id, g.Title, g.Description, string(tags), g.Owner)
			}
			hub.exec("UPDATE games SET yanked_at = 2, yank_reason = 'broken' WHERE id = 'withdrawn-game'")
			for index, o := range test.Operations {
				want := test.Expected[index]
				var response *httptest.ResponseRecorder
				broken := o.CommitOK != nil && !*o.CommitOK
				if broken {
					hub.exec("CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
				}
				as, target := signers[o.UserID], "/api/v1/games/"+o.GameID
				picture := file.Pictures[o.Picture]
				content, err := hex.DecodeString(picture.Hex)
				if err != nil {
					t.Fatal(err)
				}
				switch o.Action {
				case "edit":
					response = send(t, handler, now, as, "PUT", target, "application/json", o.Request)
				case "set_picture":
					response = send(t, handler, now, as, "PUT", target+"/picture", picture.MIME, content)
				case "remove_picture":
					response = send(t, handler, now, as, "DELETE", target+"/picture", "", nil)
				case "add_screenshot":
					response = send(t, handler, now, as, "POST", target+"/screenshots", picture.MIME, content)
				case "remove_screenshot":
					response = send(t, handler, now, as, "DELETE", target+"/screenshots/"+o.SHA256, "", nil)
				case "get_picture":
					response = send(t, handler, now, signers["user_ben_1234"], "GET", "/api/v1/pictures/"+o.SHA256, "", nil)
				default:
					t.Fatalf("unknown action %s", o.Action)
				}
				if broken {
					hub.exec("DROP TRIGGER broken")
				}
				if response.Code != want.Status {
					t.Fatalf("operation %d: got %d %s, want %d", index+1, response.Code, response.Body, want.Status)
				}
				if o.Action == "get_picture" && want.Status == 200 {
					header := response.Header()
					if hashOf(response.Body.Bytes()) != o.SHA256 || header.Get("Cache-Control") != "private, immutable" ||
						header.Get("X-Content-Type-Options") != "nosniff" || !validPicture(header.Get("Content-Type"), response.Body.Bytes()) {
						t.Errorf("operation %d: wrong picture, %v", index+1, header)
					}
					continue
				}
				var answer map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
					t.Fatal(err)
				}
				if want.Error != "" {
					if answer["error"] != want.Error {
						t.Errorf("operation %d: got %v, want %s", index+1, answer, want.Error)
					}
					continue
				}
				got := map[string]any{"title": answer["title"], "description_md": answer["description_md"], "tags": answer["tags"], "picture": nil, "screenshots": []any{}, "players": answer["players"]}
				if shown, ok := answer["picture"].(map[string]any); ok {
					got["picture"] = shown["sha256"]
					if len(shown) != 3 || shown["size"] == 0.0 || shown["mime"] == "" {
						t.Errorf("operation %d: picture %v", index+1, shown)
					}
				}
				for _, entry := range answer["screenshots"].([]any) {
					shot := entry.(map[string]any)
					got["screenshots"] = append(got["screenshots"].([]any), shot["sha256"])
					if len(shot) != 3 || shot["size"] == 0.0 || shot["mime"] != "image/png" {
						t.Errorf("operation %d: screenshot %v", index+1, shot)
					}
				}
				if !reflect.DeepEqual(got, want.Game) {
					t.Errorf("operation %d: got %v, want %v", index+1, got, want.Game)
				}
			}
			rows, err := hub.db.Query("SELECT action, actor_user_id, details_json FROM audit_log ORDER BY rowid")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			audit := []map[string]any{}
			for rows.Next() {
				var action, actor, text string
				if err := rows.Scan(&action, &actor, &text); err != nil {
					t.Fatal(err)
				}
				entry := map[string]any{}
				if err := json.Unmarshal([]byte(text), &entry); err != nil {
					t.Fatal(err)
				}
				entry["action"], entry["actor"] = action, actor
				audit = append(audit, entry)
			}
			if err := rows.Err(); err != nil || !reflect.DeepEqual(audit, test.Audit) {
				t.Errorf("audit %v (%v), want %v", audit, err, test.Audit)
			}
			var unused int
			if err := hub.db.QueryRow("SELECT count(*) FROM pictures WHERE sha256 NOT IN (SELECT picture_sha256 FROM games WHERE picture_sha256 IS NOT NULL UNION SELECT sha256 FROM screenshots)").Scan(&unused); err != nil || unused != 0 {
				t.Errorf("%d unused pictures, %v", unused, err)
			}
		})
	}
}

func TestPictureLimits(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	handler := newHandler(hub.server)
	const target = "/api/v1/games/quake-iii/picture"
	for name, test := range map[string]struct {
		as     signer
		target string
		size   int
		status int
	}{
		"too large":      {flo, target, maxPicture + 1, 413},
		"largest":        {flo, target, maxPicture, 422}, // read completely, but not an image
		"stranger":       {newSigner(2), target, maxPicture + 1, 401},
		"client":         {flo, "/api/v1/games/@miese-client/picture", 1, 400},
		"unknown format": {flo, target, 0, 422},
	} {
		if response := send(t, handler, now, test.as, "PUT", test.target, "image/png", make([]byte, test.size)); response.Code != test.status {
			t.Errorf("%s: got %d %s, want %d", name, response.Code, response.Body, test.status)
		}
	}
	if response := send(t, handler, now, flo, "DELETE", "/api/v1/games/quake-iii/screenshots/other", "", nil); response.Code != 400 {
		t.Errorf("wrong screenshot hash: got %d", response.Code)
	}
	if response := send(t, handler, now, flo, "GET", "/api/v1/pictures/other", "", nil); response.Code != 400 {
		t.Errorf("wrong hash: got %d", response.Code)
	}
	if response := send(t, handler, now, flo, "PUT", "/api/v1/games/@miese-client", "", []byte(`{"title":"x","description_md":"","tags":[]}`)); response.Code != 400 {
		t.Errorf("client edit: got %d", response.Code)
	}
}
