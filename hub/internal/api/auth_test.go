package api

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"

	"github.com/miese-gg/lan/hub/internal/config"
	"github.com/miese-gg/lan/hub/internal/store"
)

const publicURL = "http://lanbox.local:8080"

// testHub is a server with a real, empty database and a fixed clock.
type testHub struct {
	*server
	t  *testing.T
	db *sql.DB
}

func newTestHub(t *testing.T, now time.Time) testHub {
	t.Helper()
	dir := t.TempDir()
	opened, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.Close() })
	db, err := sql.Open("sqlite", filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return testHub{&server{
		config: config.Config{PublicURL: publicURL},
		store:  opened,
		log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		now:    func() time.Time { return now },
	}, t, db}
}

func (h testHub) exec(query string, args ...any) {
	h.t.Helper()
	if _, err := h.db.Exec(query, args...); err != nil {
		h.t.Fatal(err)
	}
}

func (h testHub) addUser(pubkey string) {
	h.t.Helper()
	h.exec("INSERT INTO users VALUES ('user_flo_1234', 'Flo', 'flo', 'member', 'x', 1, NULL)")
	h.exec("INSERT INTO user_keys VALUES (?, 'user_flo_1234', 1, NULL, 'registration', NULL, NULL)", pubkey)
}

func TestSharedVectorsWithDatabase(t *testing.T) {
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/nip98-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		PublicKeyHex string `json:"public_key_hex"`
		Cases        []struct {
			Name          string
			ExpectedError *string `json:"expected_error"`
			Authorization string
			ServerTime    int64 `json:"server_time"`
			Request       struct {
				Method, URL string
				BodyHex     *string `json:"body_hex"`
			}
			EndpointPolicy string   `json:"endpoint_policy"`
			KeyStatus      string   `json:"key_status"`
			SeenEventIDs   []string `json:"seen_event_ids"`
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	tested := 0
	for _, test := range file.Cases {
		// Registration and key replacement get their own routes later.
		if test.EndpointPolicy != "member" {
			continue
		}
		tested++
		t.Run(test.Name, func(t *testing.T) {
			hub := newTestHub(t, time.Unix(test.ServerTime, 0))
			switch test.KeyStatus {
			case "active":
				hub.addUser(file.PublicKeyHex)
			case "revoked":
				hub.addUser(file.PublicKeyHex)
				hub.exec("UPDATE user_keys SET revoked_at = 2")
			case "unknown":
			default:
				t.Fatalf("unknown key status %q", test.KeyStatus)
			}
			for _, id := range test.SeenEventIDs {
				hub.exec("INSERT INTO auth_events VALUES (?, ?)", id, test.ServerTime)
			}
			var body io.Reader
			if test.Request.BodyHex != nil {
				content, err := hex.DecodeString(*test.Request.BodyHex)
				if err != nil {
					t.Fatal(err)
				}
				body = bytes.NewReader(content)
			}
			request := httptest.NewRequest(test.Request.Method, strings.TrimPrefix(test.Request.URL, publicURL), body)
			request.Header.Set("Authorization", test.Authorization)

			user, _, err := hub.authenticateMember(request, smallBody)
			if test.ExpectedError == nil {
				if err != nil || user.PubKey != file.PublicKeyHex {
					t.Errorf("got %+v, %v", user, err)
				}
			} else if err == nil || err.Error() != *test.ExpectedError {
				t.Errorf("got %v, want %s", err, *test.ExpectedError)
			}
		})
	}
	if tested == 0 {
		t.Fatal("no cases")
	}
}

// signer creates signed requests like a client does.
type signer struct {
	key *btcec.PrivateKey
	// nonces makes equal requests in the same second distinguishable, as clients must do.
	nonces bool
}

func newSigner(seed byte) signer {
	key, _ := btcec.PrivKeyFromBytes(bytes.Repeat([]byte{seed}, 32))
	return signer{key: key}
}

func (s signer) pubkey() string { return hex.EncodeToString(schnorr.SerializePubKey(s.key.PubKey())) }

// authorize signs a request. A nil body means that the request has none.
func (s signer) authorize(t *testing.T, at time.Time, method, url string, body []byte) string {
	t.Helper()
	tags := [][]string{{"u", url}, {"method", method}}
	if s.nonces {
		tags = append(tags, []string{"nonce", rand.Text()})
	}
	if body != nil {
		tags = append(tags, []string{"payload", fmt.Sprintf("%x", sha256.Sum256(body))})
	}
	encode := func(value any) []byte {
		var out bytes.Buffer
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			t.Fatal(err)
		}
		return bytes.TrimSpace(out.Bytes())
	}
	id := sha256.Sum256(encode([]any{0, s.pubkey(), at.Unix(), 27235, tags, ""}))
	signature, err := schnorr.Sign(s.key, id[:])
	if err != nil {
		t.Fatal(err)
	}
	return "Nostr " + base64.StdEncoding.EncodeToString(encode(map[string]any{
		"id": hex.EncodeToString(id[:]), "pubkey": s.pubkey(), "created_at": at.Unix(), "kind": 27235,
		"tags": tags, "content": "", "sig": hex.EncodeToString(signature.Serialize()),
	}))
}

// TestCurrentIdentity uses real HTTP connections, so that the raw request target and empty
// bodies look exactly as they do in practice.
func TestCurrentIdentity(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	web := httptest.NewServer(newHandler(hub.server))
	defer web.Close()

	send := func(target string, body []byte, headers ...string) (int, string) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		request, err := http.NewRequest("GET", web.URL+target, reader)
		if err != nil {
			t.Fatal(err)
		}
		request.Header["Authorization"] = headers
		response, err := web.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, strings.TrimSpace(string(content))
	}

	const me = "/api/v1/auth/me"
	want := fmt.Sprintf(`{"user_id":"user_flo_1234","active_pubkey":"%s","nickname":"Flo","role":"member"}`, flo.pubkey())
	const refused = `{"error":"authentication_required"}`
	first := flo.authorize(t, now, "GET", publicURL+me, nil)
	large := bytes.Repeat([]byte("x"), smallBody+1)
	for _, test := range []struct {
		name    string
		target  string
		body    []byte
		headers []string
		status  int
		content string
	}{
		{"valid", me, nil, []string{first}, 200, want},
		{"replay", me, nil, []string{first}, 401, refused},
		{"unsigned", me, nil, nil, 401, refused},
		{"two headers", me, nil, []string{flo.authorize(t, now, "GET", publicURL+me+"?1", nil), first}, 401, refused},
		{"exact query spelling", me + "?a=%2f&b", nil, []string{flo.authorize(t, now, "GET", publicURL+me+"?a=%2f&b", nil)}, 200, want},
		{"other query spelling", me + "?a=%2F&b", nil, []string{flo.authorize(t, now, "GET", publicURL+me+"?a=%2f&b", nil)}, 401, refused},
		{"address used by the connection", me, nil, []string{flo.authorize(t, now, "GET", web.URL+me, nil)}, 401, refused},
		{"signed empty body that was not sent", me, nil, []string{flo.authorize(t, now, "GET", publicURL+me, []byte{})}, 401, refused},
		{"unknown user", me, nil, []string{newSigner(2).authorize(t, now, "GET", publicURL+me, nil)}, 401, refused},
		{"large body", me, large, []string{flo.authorize(t, now, "GET", publicURL+me, large)}, 400, `{"error":"invalid_request"}`},
	} {
		if status, content := send(test.target, test.body, test.headers...); status != test.status || content != test.content {
			t.Errorf("%s: got %d %s", test.name, status, content)
		}
	}

	careful := signer{flo.key, true}
	for range 3 {
		if status, content := send(me+"?same", nil, careful.authorize(t, now, "GET", publicURL+me+"?same", nil)); status != 200 {
			t.Errorf("equal request with nonce: got %d %s", status, content)
		}
	}

	// Written by hand, because Go's client decides itself how to send an empty body.
	for name, test := range map[string]struct {
		header string
		signed []byte
		want   string
	}{
		"empty body, signed":     {"Content-Length: 0", []byte{}, "HTTP/1.1 200 OK"},
		"empty body, not signed": {"Content-Length: 0", nil, "HTTP/1.1 200 OK"},
		"no body, signed":        {"X-Nothing: 0", []byte{}, "HTTP/1.1 401 Unauthorized"},
		"no body, not signed":    {"X-Nothing: 0", nil, "HTTP/1.1 200 OK"},
	} {
		target := me + "?" + strings.NewReplacer(" ", "-", ",", "").Replace(name)
		connection, err := net.Dial("tcp", web.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: hub\r\nConnection: close\r\n%s\r\nAuthorization: %s\r\n\r\n",
			target, test.header, flo.authorize(t, now, "GET", publicURL+target, test.signed))
		answer, err := io.ReadAll(connection)
		connection.Close()
		if status, _, _ := strings.Cut(string(answer), "\r\n"); err != nil || status != test.want {
			t.Errorf("%s: got %q (%v), want %q", name, status, err, test.want)
		}
	}

	hub.exec("DROP TABLE auth_events")
	fresh := flo.authorize(t, now, "GET", publicURL+me+"?new", nil)
	if status, content := send(me+"?new", nil, fresh); status != 503 || content != `{"error":"hub_unavailable"}` {
		t.Errorf("broken database: got %d %s", status, content)
	}
}

func hashOf(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
