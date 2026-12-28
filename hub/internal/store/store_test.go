package store

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func files(scripts ...string) fs.FS {
	result := fstest.MapFS{}
	for index, script := range scripts {
		result["000"+string(rune('1'+index))+"_test.sql"] = &fstest.MapFile{Data: []byte(script)}
	}
	return result
}

func mustOpen(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func version(t *testing.T, store *Store) (version int) {
	t.Helper()
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestOpenCreatesPrivateDatabase(t *testing.T) {
	// Characters with a special meaning in URLs must not change the file name.
	dir := filepath.Join(t.TempDir(), "new folder", "100% #1?")
	store := mustOpen(t, dir)
	if err := store.Ready(context.Background()); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, "hub.db"): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}
}

func TestConnectionSettings(t *testing.T) {
	store := mustOpen(t, t.TempDir())
	for pragma, want := range map[string]string{"journal_mode": "wal", "foreign_keys": "1", "synchronous": "2", "busy_timeout": "5000"} {
		var got string
		if err := store.db.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", pragma, got, err, want)
		}
	}
}

func TestReopenKeepsData(t *testing.T) {
	dir := t.TempDir()
	first := mustOpen(t, dir)
	if _, err := first.db.Exec("INSERT INTO users VALUES ('user_1', 'Flo', 'flo', 'admin', 'x', 1, NULL)"); err != nil {
		t.Fatal(err)
	}
	first.Close()
	second := mustOpen(t, dir)
	var count int
	if err := second.db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil || count != 1 {
		t.Errorf("found %d users (%v), want 1", count, err)
	}
}

func TestMigrationsRunOnceAndInOrder(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	one, two := "CREATE TABLE a (n INTEGER); INSERT INTO a VALUES (1);", "INSERT INTO a VALUES (2);"
	for _, scripts := range [][]string{{one}, {one, two}, {one, two}} {
		store, err := open(ctx, dir, files(scripts...))
		if err != nil {
			t.Fatal(err)
		}
		var sum int
		if err := store.db.QueryRow("SELECT sum(n) FROM a").Scan(&sum); err != nil {
			t.Fatal(err)
		}
		if want := len(scripts) * (len(scripts) + 1) / 2; sum != want || version(t, store) != len(scripts) {
			t.Errorf("sum %d, version %d after %d migrations", sum, version(t, store), len(scripts))
		}
		store.Close()
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	if _, err := open(ctx, dir, files("CREATE TABLE a (n INTEGER); this is not SQL;")); err == nil {
		t.Fatal("broken migration was accepted")
	}
	store, err := open(ctx, dir, files("CREATE TABLE a (n INTEGER);"))
	if err != nil {
		t.Fatalf("a part of the failed migration remained: %v", err)
	}
	store.Close()
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	store, err := open(ctx, dir, files("CREATE TABLE a (n INTEGER);", "CREATE TABLE b (n INTEGER);"))
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if _, err := open(ctx, dir, files("CREATE TABLE a (n INTEGER);")); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("got %v, want a version error", err)
	}
}

func TestSimultaneousStart(t *testing.T) {
	dir := t.TempDir()
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			store, err := Open(context.Background(), dir)
			if err != nil {
				t.Error(err)
				return
			}
			store.Close()
		})
	}
	group.Wait()
}

func TestUserRules(t *testing.T) {
	store := mustOpen(t, t.TempDir())
	key := func(character string) string { return strings.Repeat(character, 64) }
	for _, step := range []struct {
		name  string
		ok    bool
		query string
		args  []any
	}{
		{"first user", true, "INSERT INTO users VALUES ('user_1', 'Flo', 'flo', 'admin', 'x', 1, NULL)", nil},
		{"same nickname", false, "INSERT INTO users VALUES ('user_2', 'FLO', 'flo', 'member', 'x', 1, NULL)", nil},
		{"unknown role", false, "INSERT INTO users VALUES ('user_2', 'Anni', 'anni', 'owner', 'x', 1, NULL)", nil},
		{"first key", true, "INSERT INTO user_keys VALUES (?, 'user_1', 1, NULL, 'registration', NULL, NULL)", []any{key("a")}},
		{"second active key", false, "INSERT INTO user_keys VALUES (?, 'user_1', 2, NULL, 'recovery', NULL, NULL)", []any{key("b")}},
		{"key of unknown user", false, "INSERT INTO user_keys VALUES (?, 'user_9', 1, NULL, 'registration', NULL, NULL)", []any{key("b")}},
		{"revoke", true, "UPDATE user_keys SET revoked_at = 2", nil},
		{"reused key", false, "INSERT INTO user_keys VALUES (?, 'user_1', 2, NULL, 'recovery', NULL, NULL)", []any{key("a")}},
		{"rotation without proof", false, "INSERT INTO user_keys VALUES (?, 'user_1', 2, NULL, 'rotation', NULL, NULL)", []any{key("b")}},
		{"rotation with proof", true, "INSERT INTO user_keys VALUES (?, 'user_1', 2, NULL, 'rotation', 's1', 's2')", []any{key("b")}},
	} {
		if _, err := store.db.Exec(step.query, step.args...); (err == nil) != step.ok {
			t.Errorf("%s: got error %v, want success %t", step.name, err, step.ok)
		}
	}
}

func TestExistingHubsGetTheClientEntry(t *testing.T) {
	scripts, err := fs.Sub(embedded, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(scripts, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	before := fstest.MapFS{}
	for _, name := range names[:6] {
		content, err := fs.ReadFile(scripts, name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: content}
	}
	dir := t.TempDir()
	old, err := open(t.Context(), dir, before)
	if err != nil {
		t.Fatal(err)
	}
	old.mustExec(t, "INSERT INTO users VALUES ('user_a', 'a', 'a', 'member', 'x', 1, NULL), ('user_b', 'b', 'b', 'admin', 'x', 3, NULL), ('user_c', 'c', 'c', 'admin', 'x', 2, NULL)")
	old.Close()
	game, err := mustOpen(t, dir).Game(t.Context(), ClientGameID)
	if err != nil || game.Owner.ID != "user_c" {
		t.Errorf("got %+v, %v", game, err)
	}
}
