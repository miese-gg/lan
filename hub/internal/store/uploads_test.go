package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

const (
	uploader = "user_flo_1234"
	other    = "user_anni_1234"
)

func withUploader(t *testing.T) *Store {
	t.Helper()
	store := mustOpen(t, t.TempDir())
	for _, id := range []string{uploader, other} {
		store.mustExec(t, "INSERT INTO users VALUES (?, ?, ?, 'member', 'x', 1, NULL)", id, id, id)
	}
	return store
}

func (s *Store) addRelease(t *testing.T, game, id string, seq int, yanked bool) {
	t.Helper()
	var at, reason any
	if yanked {
		at, reason = 5, "broken"
	}
	s.mustExec(t, "INSERT INTO releases VALUES (?, ?, ?, ?, 'key', '{}', 'sig', '[]', 1, ?, ?)", id, game, fmt.Sprint("v", seq), seq, at, reason)
}

// TestSharedUploadVectors runs all cases except simulated database failures, which have their
// own test. Vector times are in seconds.
func TestSharedUploadVectors(t *testing.T) {
	type content struct {
		Hex string `json:"$bytes_hex"`
	}
	type operation struct {
		Action, Owner, SHA256 string
		Now                   int64
		CommitOK              bool   `json:"commit_ok"`
		UploadID              string `json:"upload_id"`
		Offset                int64
		ChunkHex              string `json:"chunk_hex"`
		Request               struct {
			SHA256   string `json:"expected_sha256"`
			Size     int64  `json:"expected_size"`
			Filename string
			MIME     string
		}
	}
	var file struct {
		Fixtures struct {
			MaxChunk int64 `json:"max_chunk_size"`
			Sessions map[string]struct {
				Owner     string
				SHA256    string `json:"expected_sha256"`
				Size      int64  `json:"expected_size"`
				Filename  string
				MIME      string
				Offset    int64
				Temp      *content `json:"temp_bytes"`
				Status    string
				ExpiresAt int64 `json:"expires_at"`
			}
			Artifacts map[string]struct {
				Bytes       content
				Filename    string
				MIME        string
				UnusedSince int64 `json:"unused_since"`
			}
		}
		Cases []struct {
			Name       string
			Operations []operation
			Expected   []map[string]any
			Final      struct {
				Status    map[string]string  `json:"session_status"`
				Offsets   map[string]int64   `json:"offsets"`
				Temp      map[string]*string `json:"temp_hex"`
				Artifacts map[string]string
				ExpiresAt map[string]int64 `json:"expires_at"`
			}
		}
	}
	readVectors(t, "artifact-upload-state-v1.json", &file)
	unhex := func(text string) []byte {
		data, err := hex.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	reasons := map[error]string{
		ErrUploadNotFound: "not_owner", ErrUploadExpired: "expired", ErrUploadIncomplete: "incomplete",
		ErrUploadHashMismatch: "hash_mismatch", ErrDeclarationConflict: "declaration_conflict", ErrEmptyChunk: "empty_chunk",
		ErrChunkTooLarge: "chunk_too_large", ErrChunkOverflow: "declaration_overflow", ErrOffsetMismatch: "offset_mismatch",
		ErrUploadClosed: "already_complete", ErrArtifactNotFound: "artifacts_missing",
	}
	tested := 0
cases:
	for _, test := range file.Cases {
		for _, o := range test.Operations {
			if !o.CommitOK {
				continue cases
			}
		}
		tested++
		t.Run(test.Name, func(t *testing.T) {
			ctx, store := context.Background(), withUploader(t)
			store.maxChunk = file.Fixtures.MaxChunk
			store.mustExec(t, "INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at) VALUES ('game', 'Game', '', '[]', ?, 1)", uploader)
			store.addRelease(t, "game", "release", 1, false)
			for hash, a := range file.Fixtures.Artifacts {
				data := unhex(a.Bytes.Hex)
				if err := os.WriteFile(store.artifactPath(hash), data, 0o600); err != nil {
					t.Fatal(err)
				}
				store.mustExec(t, "INSERT INTO artifacts VALUES (?, ?, ?, ?, '[]', 1, ?)", hash, len(data), a.Filename, a.MIME, a.UnusedSince*1000)
			}
			for id, u := range file.Fixtures.Sessions {
				store.mustExec(t, "INSERT INTO uploads VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", id, u.Owner, u.SHA256, u.Size, u.Filename, u.MIME, u.Offset, u.Status, u.ExpiresAt*1000)
				if u.Temp != nil {
					if err := os.WriteFile(store.uploadPath(id), unhex(u.Temp.Hex), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}

			for index, o := range test.Operations {
				now, got := time.Unix(o.Now, 0), map[string]any{}
				var upload Upload
				var err error
				status := 200
				switch o.Action {
				case "create":
					var created bool
					upload, created, err = store.CreateUpload(ctx, o.Owner, o.UploadID, Declaration{o.Request.SHA256, o.Request.Size, o.Request.Filename, o.Request.MIME}, now)
					if created {
						status = 201
					}
				case "patch":
					chunk := unhex(o.ChunkHex)
					upload, err = store.AppendChunk(ctx, o.Owner, o.UploadID, o.Offset, int64(len(chunk)), bytes.NewReader(chunk), sha(chunk), now)
				case "complete":
					_, upload, err = store.CompleteUpload(ctx, o.Owner, o.UploadID, now)
				case "status":
					upload, err = store.Upload(ctx, o.Owner, o.UploadID, now)
				case "cleanup", "delete_unused":
					clean := store.ExpireUploads
					if o.Action == "delete_unused" {
						clean = store.DeleteUnusedArtifacts
					}
					var count int
					count, err = clean(ctx, now)
					got["cleanup_count"] = float64(count)
				case "reference": // stands for publishing a release with this file
					if _, err = store.Artifact(ctx, o.SHA256); err == nil {
						store.mustExec(t, "INSERT INTO release_artifacts VALUES ('release', ?)", o.SHA256)
						status, got["artifact_sha256"] = 201, o.SHA256
					}
				default:
					t.Fatalf("unknown action %s", o.Action)
				}
				got["reason"] = "ok"
				for known, label := range reasons {
					if errors.Is(err, known) {
						got["reason"], err = label, nil
						status = 0
						break
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				if upload.ID != "" {
					got["upload_id"], got["offset"], got["session_status"], got["expires_at"] = upload.ID, float64(upload.Offset), upload.Status, float64(upload.ExpiresAt/1000)
					if upload.Status == "complete" {
						got["artifact_sha256"] = upload.SHA256
					}
				}
				want := test.Expected[index]
				for name, value := range want {
					// The hub reports no upload for some errors; the HTTP tests cover their statuses.
					if name == "status" && status != 0 && value != float64(status) {
						t.Errorf("operation %d: status %d, want %v", index+1, status, value)
					}
					if name == "status" || upload.ID == "" && name != "reason" && name != "cleanup_count" && name != "artifact_sha256" || name == "session_status" && value == "failed" {
						continue
					}
					if got[name] != value {
						t.Errorf("operation %d: %s is %v, want %v", index+1, name, got[name], value)
					}
				}
			}

			rows, err := store.db.Query(uploadColumns)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			count := 0
			for rows.Next() {
				count++
				u, err := scanUpload(rows)
				if err != nil {
					t.Fatal(err)
				}
				if u.Status != test.Final.Status[u.ID] || u.Offset != test.Final.Offsets[u.ID] || u.ExpiresAt != test.Final.ExpiresAt[u.ID]*1000 {
					t.Errorf("%s ended as %+v", u.ID, u)
				}
				data, err := os.ReadFile(store.uploadPath(u.ID))
				if want := test.Final.Temp[u.ID]; want == nil && !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s still has %q (%v)", u.ID, data, err)
				} else if want != nil && hex.EncodeToString(data) != *want {
					t.Errorf("%s has %x, want %s", u.ID, data, *want)
				}
			}
			if count != len(test.Final.Status) {
				t.Errorf("%d uploads, want %d", count, len(test.Final.Status))
			}
			stored, err := os.ReadDir(store.artifactPath(""))
			if err != nil || len(stored) != len(test.Final.Artifacts) {
				t.Errorf("%d files (%v), want %d", len(stored), err, len(test.Final.Artifacts))
			}
			for hash, want := range test.Final.Artifacts {
				_, file, err := store.OpenArtifact(ctx, hash)
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(file)
				file.Close()
				if err != nil || hex.EncodeToString(data) != want || sha(data) != hash {
					t.Errorf("file %s has %x (%v)", hash, data, err)
				}
			}
		})
	}
	if tested < 25 {
		t.Errorf("only %d cases were tested", tested)
	}
}

func declare(data []byte) Declaration {
	return Declaration{sha(data), int64(len(data)), "game.zip", "application/zip"}
}

func send(t *testing.T, store *Store, id string, offset int64, chunk []byte) error {
	t.Helper()
	_, err := store.AppendChunk(context.Background(), uploader, id, offset, int64(len(chunk)), bytes.NewReader(chunk), sha(chunk), start)
	return err
}

func TestInterruptedAndWrongChunksCanBeRepeated(t *testing.T) {
	ctx, store, data := context.Background(), withUploader(t), []byte("abcdefgh")
	if _, _, err := store.CreateUpload(ctx, uploader, "up", declare(data), start); err != nil {
		t.Fatal(err)
	}
	if err := send(t, store, "up", 0, data[:2]); err != nil {
		t.Fatal(err)
	}
	broken := io.MultiReader(strings.NewReader("XX"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if _, err := store.AppendChunk(ctx, uploader, "up", 2, 6, broken, sha(data[2:]), start); !errors.Is(err, ErrChunkIncomplete) {
		t.Errorf("interrupted: got %v", err)
	}
	if _, err := store.AppendChunk(ctx, uploader, "up", 2, 6, strings.NewReader("XXXXXX"), sha(data[2:]), start); !errors.Is(err, ErrChunkHashMismatch) {
		t.Errorf("other bytes than signed: got %v", err)
	}
	if upload, err := store.Upload(ctx, uploader, "up", start); err != nil || upload.Offset != 2 {
		t.Errorf("offset %d, %v", upload.Offset, err)
	}
	for offset := 2; offset < 8; offset += 3 {
		if err := send(t, store, "up", int64(offset), data[offset:offset+3]); err != nil {
			t.Fatal(err)
		}
	}
	if artifact, _, err := store.CompleteUpload(ctx, uploader, "up", start); err != nil || artifact.Declaration != declare(data) {
		t.Errorf("got %+v, %v", artifact, err)
	}
}

func TestPieces(t *testing.T) {
	ctx, store := context.Background(), withUploader(t)
	data := bytes.Repeat([]byte("miese.gg"), (2*PieceSize+8)/8)
	if _, _, err := store.CreateUpload(ctx, uploader, "up", declare(data), start); err != nil {
		t.Fatal(err)
	}
	if err := send(t, store, "up", 0, data); err != nil {
		t.Fatal(err)
	}
	artifact, _, err := store.CompleteUpload(ctx, uploader, "up", start)
	want := []string{sha(data[:PieceSize]), sha(data[PieceSize : 2*PieceSize]), sha(data[2*PieceSize:])}
	if err != nil || !reflect.DeepEqual(artifact.Pieces, want) {
		t.Errorf("pieces %v, %v", artifact.Pieces, err)
	}
	rows := auditRows(t, store)
	if len(rows) != 1 || rows[0].Action != "artifact_create" || rows[0].ActorUserID != uploader || rows[0].Details["sha256"] != sha(data) {
		t.Errorf("audit %+v", rows)
	}
}

func TestDatabaseFailureKeepsBytes(t *testing.T) {
	ctx, store, data := context.Background(), withUploader(t), []byte("abcdefgh")
	if _, _, err := store.CreateUpload(ctx, uploader, "up", declare(data), start); err != nil {
		t.Fatal(err)
	}
	failing := func(event string) func() {
		store.mustExec(t, "CREATE TRIGGER broken BEFORE "+event+" BEGIN SELECT RAISE(ABORT, 'broken'); END")
		return func() { store.mustExec(t, "DROP TRIGGER broken") }
	}
	repair := failing("UPDATE ON uploads")
	if err := send(t, store, "up", 0, data); err == nil {
		t.Error("chunk was accepted")
	}
	repair()
	if err := send(t, store, "up", 0, data); err != nil {
		t.Fatal(err)
	}
	repair = failing("INSERT ON audit_log")
	if _, _, err := store.CompleteUpload(ctx, uploader, "up", start); err == nil {
		t.Error("upload was completed")
	}
	if _, err := store.Artifact(ctx, sha(data)); !errors.Is(err, ErrArtifactNotFound) {
		t.Errorf("file is visible: %v", err)
	}
	repair()
	// The file was already moved, exactly as after a crash at this point.
	if _, err := os.Stat(store.uploadPath("up")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the test does not cover a moved file: %v", err)
	}
	if _, upload, err := store.CompleteUpload(ctx, uploader, "up", start); err != nil || upload.Status != "complete" {
		t.Errorf("retry: %+v, %v", upload, err)
	}
}

func TestParallelUploadsOfSameContent(t *testing.T) {
	ctx, store, data := context.Background(), withUploader(t), []byte("abcdefgh")
	var group sync.WaitGroup
	for _, owner := range []string{uploader, other} {
		if _, created, err := store.CreateUpload(ctx, owner, "up-"+owner, declare(data), start); err != nil || !created {
			t.Fatal(created, err)
		}
	}
	for _, owner := range []string{uploader, other} {
		var accepted atomic.Int32
		for range 4 {
			group.Go(func() {
				_, err := store.AppendChunk(ctx, owner, "up-"+owner, 0, 8, bytes.NewReader(data), sha(data), start)
				if err == nil {
					accepted.Add(1)
				} else if !errors.Is(err, ErrOffsetMismatch) {
					t.Error(err)
				}
			})
		}
		group.Wait()
		if accepted.Load() != 1 {
			t.Errorf("chunk accepted %d times", accepted.Load())
		}
	}
	for _, owner := range []string{uploader, other, uploader, other} {
		group.Go(func() {
			if _, _, err := store.CompleteUpload(ctx, owner, "up-"+owner, start); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if rows := auditRows(t, store); len(rows) != 1 {
		t.Errorf("%d audit entries", len(rows))
	}
	left, err := os.ReadDir(store.uploadPath(""))
	if err != nil || len(left) != 0 || len(store.uploads.held) != 0 {
		t.Errorf("%d temporary files, %d locks (%v)", len(left), len(store.uploads.held), err)
	}
}

func TestUploadLimits(t *testing.T) {
	ctx, store := context.Background(), withUploader(t)
	free := int64(reservedSpace + 100)
	store.freeSpace = func(string) (int64, error) { return free, nil }
	declared := func(name string, size int64) Declaration { return Declaration{sha([]byte(name)), size, "f", "a/b"} }
	if _, _, err := store.CreateUpload(ctx, uploader, "a", declared("a", 101), start); !errors.Is(err, ErrNoSpace) {
		t.Errorf("too large: %v", err)
	}
	if _, _, err := store.CreateUpload(ctx, uploader, "a", declared("a", 60), start); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.CreateUpload(ctx, other, "b", declared("b", 41), start); !errors.Is(err, ErrNoSpace) {
		t.Errorf("space was promised twice: %v", err)
	}
	free = 1 << 40
	for index := range maxActive - 1 {
		if _, _, err := store.CreateUpload(ctx, uploader, fmt.Sprint(index), declared(fmt.Sprint(index), 1), start); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := store.CreateUpload(ctx, uploader, "more", declared("more", 1), start); !errors.Is(err, ErrTooManyUploads) {
		t.Errorf("too many: %v", err)
	}
	if _, _, err := store.CreateUpload(ctx, other, "b", declared("b", 41), start); err != nil {
		t.Errorf("limits are shared between users: %v", err)
	}
	if _, _, err := store.CreateUpload(ctx, uploader, "later", declared("a", 60), start.Add(uploadLifetime)); err != nil {
		t.Errorf("expired uploads still count: %v", err)
	}
}

func TestOpenDownloadSurvivesDeletion(t *testing.T) {
	ctx, store, data := context.Background(), withUploader(t), []byte("abcdefgh")
	if _, _, err := store.CreateUpload(ctx, uploader, "up", declare(data), start); err != nil {
		t.Fatal(err)
	}
	if err := send(t, store, "up", 0, data); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.CompleteUpload(ctx, uploader, "up", start); err != nil {
		t.Fatal(err)
	}
	_, file, err := store.OpenArtifact(ctx, sha(data))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if count, err := store.DeleteUnusedArtifacts(ctx, start.Add(unusedLifetime)); err != nil || count != 1 {
		t.Fatalf("deleted %d, %v", count, err)
	}
	if got, err := io.ReadAll(file); err != nil || !bytes.Equal(got, data) {
		t.Errorf("read %q, %v", got, err)
	}
	if _, _, err := store.OpenArtifact(ctx, sha(data)); !errors.Is(err, ErrArtifactNotFound) {
		t.Errorf("deleted file: %v", err)
	}
	if _, created, err := store.CreateUpload(ctx, uploader, "again", declare(data), start.Add(unusedLifetime)); err != nil || !created {
		t.Errorf("cannot upload again: %t, %v", created, err)
	}
}

func TestWaitingForLockCanBeCancelled(t *testing.T) {
	var lock keyedLock
	unlock, err := lock.lock(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := lock.lock(ctx, "a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	unlock()
	if unlock, err = lock.lock(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	unlock()
	if len(lock.held) != 0 {
		t.Error("lock was not forgotten")
	}
}

func TestSharedGameVectors(t *testing.T) {
	type gameData struct {
		Title       string
		Description string `json:"description_md"`
		Tags        []string
		Players     *Players
		Owner       string `json:"owner_user_id"`
		Yanked      bool
		Releases    []struct {
			Seq    int `json:"version_seq"`
			Yanked bool
		}
	}
	var file struct {
		Fixtures struct {
			Keys map[string]struct {
				UserID string `json:"user_id"`
				Status string
			}
			Games map[string]gameData
		}
		Cases []struct {
			Name       string
			Operations []struct {
				Action  string
				Key     string `json:"auth_pubkey"`
				Commit  *bool  `json:"commit_ok"`
				GameID  string `json:"game_id"`
				Request struct {
					gameData
					GameID string `json:"game_id"`
				}
				Query struct {
					Q, Tag, After string
					Limit         int
				}
			}
			Expected []struct {
				Status int
				Reason string
				Game   *struct {
					gameData
					GameID string `json:"game_id"`
					Next   int64  `json:"next_version_seq"`
					Latest *int64 `json:"latest_version_seq"`
				}
				GameIDs   []string `json:"game_ids"`
				NextAfter *string  `json:"next_after"`
			}
			Final struct {
				Owners map[string]string `json:"game_owners"`
				Audit  int               `json:"audit_events"`
			}
		}
	}
	readVectors(t, "game-state-v1.json", &file)
	tested := 0
cases:
	for _, test := range file.Cases {
		for _, o := range test.Operations {
			// Sign-in and database failures have their own tests.
			if file.Fixtures.Keys[o.Key].Status != "active" || o.Commit != nil && !*o.Commit {
				continue cases
			}
		}
		tested++
		t.Run(test.Name, func(t *testing.T) {
			ctx, store := context.Background(), withUploader(t)
			store.mustExec(t, "DELETE FROM games") // The cases bring their own entry for the client.
			for id, g := range file.Fixtures.Games {
				tags, err := json.Marshal(g.Tags)
				if err != nil {
					t.Fatal(err)
				}
				var at, reason any
				if g.Yanked {
					at, reason = 5, "broken"
				}
				least, most := g.Players.columns()
				store.mustExec(t, "INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at, yanked_at, yank_reason, players_min, players_max) VALUES (?, ?, ?, ?, ?, 1, ?, ?, ?, ?)",
					id, g.Title, g.Description, string(tags), nullable(g.Owner), at, reason, least, most)
				for _, r := range g.Releases {
					store.addRelease(t, id, fmt.Sprint(id, r.Seq), r.Seq, r.Yanked)
				}
			}
			for index, o := range test.Operations {
				want := test.Expected[index]
				status, reason := 200, "ok"
				var got Game
				var err error
				switch o.Action {
				case "create":
					var created bool
					got, created, err = store.CreateGame(ctx, file.Fixtures.Keys[o.Key].UserID, NewGame{o.Request.GameID, o.Request.Title, o.Request.Description, o.Request.Tags, o.Request.Players}, start)
					if created {
						status = 201
					}
				case "get":
					got, err = store.Game(ctx, o.GameID)
				case "list":
					query := GameQuery{o.Query.Q, o.Query.Tag, o.Query.After, 50}
					if o.Query.Limit != 0 {
						query.Limit = o.Query.Limit
					}
					var page []Game
					var next string
					page, next, err = store.Games(ctx, query)
					ids := []string{}
					for _, game := range page {
						ids = append(ids, game.ID)
					}
					if !reflect.DeepEqual(ids, want.GameIDs) || (want.NextAfter == nil) != (next == "") || want.NextAfter != nil && *want.NextAfter != next {
						t.Errorf("page %v, next %q", ids, next)
					}
				}
				switch {
				case errors.Is(err, ErrGameIDConflict):
					status, reason = 409, "game_id_conflict"
				case errors.Is(err, ErrGameNotFound):
					status, reason = 404, "game_not_found"
				case err != nil:
					t.Fatal(err)
				}
				if status != want.Status || reason != want.Reason {
					t.Errorf("operation %d: got %d %s, want %d %s", index+1, status, reason, want.Status, want.Reason)
				}
				if want.Game == nil {
					continue
				}
				last, latest := int64(0), int64(0)
				for _, release := range got.Releases {
					last = release.Seq
					if release.YankedAt == nil {
						latest = release.Seq
					}
				}
				wantLatest := int64(0)
				if want.Game.Latest != nil {
					wantLatest = *want.Game.Latest
				}
				if got.ID != want.Game.GameID || got.Title != want.Game.Title || got.DescriptionMD != want.Game.Description || !reflect.DeepEqual(got.Tags, want.Game.Tags) || !samePlayers(got.Players, want.Game.Players) ||
					got.Owner.ID != want.Game.Owner || (got.YankedAt != nil) != want.Game.Yanked || last+1 != want.Game.Next || latest != wantLatest {
					t.Errorf("operation %d: got %+v, want %+v", index+1, got, *want.Game)
				}
			}
			owners := map[string]string{}
			ids, err := store.strings(ctx, "SELECT id FROM games")
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range ids {
				game, err := store.Game(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				owners[id] = game.Owner.ID
			}
			if !reflect.DeepEqual(owners, test.Final.Owners) || len(auditRows(t, store)) != test.Final.Audit {
				t.Errorf("owners %v, %d audit entries", owners, len(auditRows(t, store)))
			}
		})
	}
	if tested < 20 {
		t.Errorf("only %d cases were tested", tested)
	}
}
