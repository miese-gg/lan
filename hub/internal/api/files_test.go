package api

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/store"
)

func TestSharedFileAndGameRequests(t *testing.T) {
	for name, valid := range map[string]func([]byte) bool{
		"artifact-uploads-v1.json": func(body []byte) bool { _, ok := parseDeclaration(body); return ok },
		"game-v1.json":             func(body []byte) bool { _, ok := parseNewGame(body); return ok },
	} {
		var file struct {
			Cases []struct {
				Name    string
				Valid   bool
				Request json.RawMessage
			}
		}
		readVectors(t, name, &file)
		if len(file.Cases) == 0 {
			t.Errorf("%s has no cases", name)
		}
		for _, test := range file.Cases {
			if valid(test.Request) != test.Valid {
				t.Errorf("%s: %s: want %t", name, test.Name, test.Valid)
			}
		}
	}
}

// upload stores a complete file directly.
func (h testHub) upload(owner string, data []byte, mime string) string {
	h.t.Helper()
	hash, id := hashOf(data), NewID("upload")
	ctx := context.Background()
	if _, _, err := h.store.CreateUpload(ctx, owner, id, store.Declaration{SHA256: hash, Size: int64(len(data)), Filename: "f", MIME: mime}, h.now()); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.store.AppendChunk(ctx, owner, id, 0, int64(len(data)), bytes.NewReader(data), hash, h.now()); err != nil {
		h.t.Fatal(err)
	}
	if _, _, err := h.store.CompleteUpload(ctx, owner, id, h.now()); err != nil {
		h.t.Fatal(err)
	}
	return hash
}

func TestSharedDownloadVectors(t *testing.T) {
	var file struct {
		Fixtures struct {
			Artifacts map[string]struct {
				Bytes struct {
					Hex string `json:"$bytes_hex"`
				}
				MIME string
			}
		}
		Cases []struct {
			Name    string
			Request struct {
				SHA256 string
				Range  *string
			}
			Expected struct {
				Status        int
				BodyHex       *string `json:"body_hex"`
				ContentLength *int    `json:"content_length"`
				ContentRange  *string `json:"content_range"`
				ContentType   string  `json:"content_type"`
				ETag          *string
				AcceptRanges  string `json:"accept_ranges"`
			}
		}
	}
	readVectors(t, "artifact-download-state-v1.json", &file)
	now := time.Unix(1_800_000_000, 0)
	hub, flo := newTestHub(t, now), newSigner(1)
	hub.addUser(flo.pubkey())
	for hash, artifact := range file.Fixtures.Artifacts {
		data, err := hex.DecodeString(artifact.Bytes.Hex)
		if err != nil {
			t.Fatal(err)
		}
		if got := hub.upload("user_flo_1234", data, artifact.MIME); got != hash {
			t.Fatalf("hash %s", got)
		}
	}
	web := httptest.NewServer(newHandler(hub.server))
	defer web.Close()
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	for index, test := range file.Cases {
		target := fmt.Sprintf("/api/v1/artifacts/%s?%d", test.Request.SHA256, index)
		request, err := http.NewRequest("GET", web.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", flo.authorize(t, now, "GET", publicURL+target, nil))
		if test.Request.Range != nil {
			request.Header.Set("Range", *test.Request.Range)
		}
		response, err := web.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		want, header := test.Expected, response.Header
		if err != nil || response.StatusCode != want.Status || header.Get("Content-Range") != text(want.ContentRange) || header.Get("ETag") != text(want.ETag) ||
			header.Get("Content-Type") != want.ContentType || header.Get("Accept-Ranges") != want.AcceptRanges ||
			want.BodyHex != nil && hex.EncodeToString(body) != *want.BodyHex || want.ContentLength != nil && response.ContentLength != int64(*want.ContentLength) {
			t.Errorf("%s: got %d %v %q (%v)", test.Name, response.StatusCode, header, body, err)
		}
	}
	if len(file.Cases) == 0 {
		t.Error("no cases")
	}
}

func TestHugeRanges(t *testing.T) {
	const huge = "99999999999999999999999"
	for text, want := range map[string][3]any{
		"bytes=" + huge + "-": {int64(1<<63 - 1), int64(7), true},
		"bytes=2-" + huge:     {int64(2), int64(7), true},
		"bytes=-" + huge:      {int64(0), int64(7), true},
		"bytes=+1-2":          {int64(0), int64(0), false},
		"bytes=1-2-3":         {int64(0), int64(0), false},
		"bytes= 1-2":          {int64(0), int64(0), false},
		"bytes=-":             {int64(0), int64(0), false},
	} {
		if start, end, valid := parseRange([]string{text}, 8); start != want[0] || end != want[1] || valid != want[2] {
			t.Errorf("%s: got %d-%d %t", text, start, end, valid)
		}
	}
}

// TestGameUploadAndDownload runs the way of a real game over real connections.
func TestGameUploadAndDownload(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	hub, flo, anni := newTestHub(t, now), newSigner(1), newSigner(2)
	hub.addUser(flo.pubkey())
	hub.exec("INSERT INTO users VALUES ('user_anni_1234', 'Anni', 'anni', 'member', 'x', 1, NULL)")
	hub.exec("INSERT INTO user_keys VALUES (?, 'user_anni_1234', 1, NULL, 'registration', NULL, NULL)", anni.pubkey())
	web := httptest.NewServer(newHandler(hub.server))
	defer web.Close()

	attempt := 0
	do := func(as signer, method, target string, body []byte, headers ...string) (int, map[string]any) {
		t.Helper()
		// Every request is unique, so that none looks like a replay.
		attempt++
		separator := "?"
		if strings.Contains(target, "?") {
			separator = "&"
		}
		target += fmt.Sprintf("%sn=%d", separator, attempt)
		signed := body
		if body == nil && method != "GET" {
			signed = nil
		}
		request, err := http.NewRequest(method, web.URL+target, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", as.authorize(t, now, method, publicURL+target, signed))
		for index := 0; index < len(headers); index += 2 {
			request.Header.Set(headers[index], headers[index+1])
		}
		response, err := web.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		var answer map[string]any
		if json.Unmarshal(content, &answer) != nil {
			answer = map[string]any{"raw": content}
		}
		return response.StatusCode, answer
	}
	expect := func(step string, status int, answer map[string]any, wantStatus int, want ...any) {
		t.Helper()
		if status != wantStatus {
			t.Fatalf("%s: got %d %v, want %d", step, status, answer, wantStatus)
		}
		for index := 0; index < len(want); index += 2 {
			if got := answer[want[index].(string)]; got != want[index+1] {
				t.Errorf("%s: %s is %v, want %v", step, want[index], got, want[index+1])
			}
		}
	}

	quake := []byte(`{"game_id":"quake-iii","title":"Quake III","description_md":"Clan maps.","tags":["shooter","arena"],"players":{"min":2,"max":16}}`)
	status, answer := do(flo, "POST", "/api/v1/games", quake)
	expect("create game", status, answer, 201, "game_id", "quake-iii", "version_rule", "newest", "next_version_seq", 1.0, "latest_release", nil,
		"selected_release", nil, "picture", nil, "yanked_at", nil, "yank_reason", nil, "created_at", "2027-01-15T08:00:00Z")
	if fmt.Sprint(answer["tags"], answer["yanked_releases"], answer["screenshots"], answer["players"]) != "[arena shooter] [] [] map[max:16 min:2]" || len(answer) != 16 {
		t.Errorf("game: %v", answer)
	}
	if owner := answer["owner"].(map[string]any); owner["nickname"] != "Flo" || owner["active_pubkey"] != flo.pubkey() {
		t.Errorf("owner: %v", owner)
	}
	status, answer = do(flo, "POST", "/api/v1/games", quake)
	expect("same game again", status, answer, 200)
	status, answer = do(anni, "POST", "/api/v1/games", quake)
	expect("claimed game", status, answer, 409, "error", "game_id_conflict")
	status, answer = do(anni, "POST", "/api/v1/games", []byte(`{"game_id":"@miese-client","title":"x","description_md":"","tags":[]}`))
	expect("reserved game", status, answer, 400, "error", "invalid_request")
	status, answer = do(anni, "GET", "/api/v1/games?q=QUAKE&limit=1", nil)
	expect("list", status, answer, 200, "next_after", nil)
	if len(answer["games"].([]any)) != 1 {
		t.Errorf("list: %v", answer)
	}
	status, answer = do(anni, "GET", "/api/v1/games?limit=0", nil)
	expect("bad list", status, answer, 400, "error", "invalid_request")
	status, answer = do(anni, "GET", "/api/v1/games/missing", nil)
	expect("missing game", status, answer, 404, "error", "game_not_found")

	// Three pieces, sent in chunks that do not match the piece size.
	data := make([]byte, 2*store.PieceSize+12345)
	random := rand.NewChaCha8([32]byte{1})
	random.Read(data)
	hash := hashOf(data)
	const uploads = "/api/v1/artifact-uploads"
	declaration := fmt.Appendf(nil, `{"expected_sha256":"%s","expected_size":%d,"filename":"quake.zip","mime":"application/zip"}`, hash, len(data))
	status, answer = do(flo, "POST", uploads, declaration)
	expect("declare", status, answer, 201, "status", "receiving", "offset", 0.0, "expected_size", float64(len(data)), "expires_at", "2027-01-16T08:00:00Z")
	upload := uploads + "/" + answer["upload_id"].(string)
	status, answer = do(flo, "POST", uploads, bytes.Replace(declaration, []byte("quake.zip"), []byte("other.zip"), 1))
	expect("other name", status, answer, 409, "error", "upload_declaration_conflict")

	const step = 3_000_000
	status, answer = do(flo, "PATCH", upload, data[:step], "Upload-Offset", "0")
	expect("first chunk", status, answer, 200, "offset", float64(step), "status", "receiving")
	status, answer = do(flo, "PATCH", upload, data[:step], "Upload-Offset", "0")
	expect("repeated chunk", status, answer, 409, "error", "upload_offset_mismatch", "offset", float64(step))
	status, answer = do(flo, "PATCH", upload, data[:1])
	expect("no offset", status, answer, 400, "error", "invalid_request")
	status, answer = do(flo, "PATCH", upload, data[:1], "Upload-Offset", "-1")
	expect("negative offset", status, answer, 400, "error", "invalid_request")
	status, answer = do(flo, "PATCH", upload, []byte{}, "Upload-Offset", fmt.Sprint(step))
	expect("empty chunk", status, answer, 400, "error", "invalid_request")
	status, answer = do(flo, "PATCH", upload, make([]byte, store.MaxChunk+1), "Upload-Offset", fmt.Sprint(step))
	expect("large chunk", status, answer, 413, "error", "upload_chunk_too_large")
	status, answer = do(anni, "PATCH", upload, data[step:step+1], "Upload-Offset", fmt.Sprint(step))
	expect("someone else's upload", status, answer, 404, "error", "upload_not_found")
	status, answer = do(newSigner(9), "PATCH", upload, data[step:step+1], "Upload-Offset", fmt.Sprint(step))
	expect("stranger", status, answer, 401, "error", "authentication_required")
	status, answer = do(flo, "POST", upload+"/complete", nil)
	expect("too early", status, answer, 409, "error", "upload_incomplete", "offset", float64(step))
	status, answer = do(flo, "GET", upload, nil)
	expect("resume", status, answer, 200, "offset", float64(step))
	for offset := step; offset < len(data); offset += step {
		status, answer = do(flo, "PATCH", upload, data[offset:min(offset+step, len(data))], "Upload-Offset", fmt.Sprint(offset))
		expect("chunk", status, answer, 200)
	}
	expect("all sent", status, answer, 200, "status", "awaiting_completion")
	status, answer = do(flo, "GET", "/api/v1/artifacts/"+hash, nil)
	expect("not visible yet", status, answer, 404, "error", "artifact_not_found")
	for range 2 {
		status, answer = do(flo, "POST", upload+"/complete", nil)
		expect("complete", status, answer, 200, "sha256", hash, "size", float64(len(data)), "filename", "quake.zip", "mime", "application/zip", "status", "complete")
	}
	status, answer = do(anni, "POST", uploads, declaration)
	expect("already there", status, answer, 200, "status", "complete", "offset", float64(len(data)))

	status, answer = do(anni, "GET", "/api/v1/artifacts/"+hash, nil)
	expect("download", status, answer, 200)
	if !bytes.Equal(answer["raw"].([]byte), data) {
		t.Error("downloaded bytes differ")
	}
	piece := fmt.Sprintf("bytes=%d-%d", store.PieceSize, 2*store.PieceSize-1)
	status, answer = do(anni, "GET", "/api/v1/artifacts/"+hash, nil, "Range", piece)
	expect("one piece", status, answer, 206)
	if !bytes.Equal(answer["raw"].([]byte), data[store.PieceSize:2*store.PieceSize]) {
		t.Error("piece differs")
	}
	status, answer = do(newSigner(9), "GET", "/api/v1/artifacts/"+hash, nil)
	expect("stranger downloads", status, answer, 401, "error", "authentication_required")

	// The signature names other bytes than the ones that arrive.
	target := upload + "?tampered"
	request, err := http.NewRequest("PATCH", web.URL+target, strings.NewReader("evil"))
	if err != nil {
		t.Fatal(err)
	}
	status, answer = do(flo, "POST", uploads, fmt.Appendf(nil, `{"expected_sha256":"%s","expected_size":4,"filename":"a","mime":"a/b"}`, hashOf([]byte("good"))))
	expect("small upload", status, answer, 201)
	target = uploads + "/" + answer["upload_id"].(string)
	request.URL.Path, request.URL.RawQuery = target, ""
	request.Header.Set("Upload-Offset", "0")
	request.Header.Set("Authorization", flo.authorize(t, now, "PATCH", publicURL+target, []byte("good")))
	response, err := web.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Errorf("tampered chunk: got %d", response.StatusCode)
	}
	status, answer = do(flo, "GET", target, nil)
	expect("nothing was added", status, answer, 200, "offset", 0.0)
}
