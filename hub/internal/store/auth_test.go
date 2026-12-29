package store

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/nip98"
)

var (
	start = time.Unix(1_800_000_000, 0)
	flo   = strings.Repeat("a", 64)
)

func withUser(t *testing.T) *Store {
	t.Helper()
	store := mustOpen(t, t.TempDir())
	for _, query := range []string{
		"INSERT INTO users VALUES ('user_flo_1234', 'Flo', 'flo', 'admin', 'x', 1, NULL)",
		"INSERT INTO user_keys VALUES ('" + flo + "', 'user_flo_1234', 1, NULL, 'registration', NULL, NULL)",
	} {
		if _, err := store.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func event(id string, at time.Time) nip98.Event {
	return nip98.Event{ID: id, PubKey: flo, CreatedAt: at.Unix()}
}

func TestAuthenticateMember(t *testing.T) {
	store, ctx := withUser(t), context.Background()
	user, err := store.AuthenticateMember(ctx, event("1", start), start)
	if want := (User{"user_flo_1234", flo, "Flo", "admin"}); err != nil || user != want {
		t.Fatalf("got %+v, %v", user, err)
	}
	if _, err := store.AuthenticateMember(ctx, event("1", start), start); !errors.Is(err, ErrReplay) {
		t.Errorf("second use: got %v", err)
	}
}

func TestInactiveKeyStillUsesEvent(t *testing.T) {
	store, ctx := withUser(t), context.Background()
	if _, err := store.db.Exec("UPDATE user_keys SET revoked_at = 2"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{ErrKeyNotActive, ErrReplay} {
		if _, err := store.AuthenticateMember(ctx, event("1", start), start); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

func TestSimultaneousReplay(t *testing.T) {
	store := withUser(t)
	var accepted atomic.Int32
	var group sync.WaitGroup
	for range 16 {
		group.Go(func() {
			_, err := store.AuthenticateMember(context.Background(), event("1", start), start)
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrReplay) {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if accepted.Load() != 1 {
		t.Errorf("accepted %d times", accepted.Load())
	}
}

func TestEventIsKeptUntilItExpires(t *testing.T) {
	store, ctx := withUser(t), context.Background()
	// Signed 60 seconds in the future, so it stays acceptable for 120 seconds.
	future := event("future", start.Add(60*time.Second))
	if _, err := store.AuthenticateMember(ctx, future, start); err != nil {
		t.Fatal(err)
	}
	last := start.Add(120 * time.Second)
	if _, err := store.AuthenticateMember(ctx, future, last); !errors.Is(err, ErrReplay) {
		t.Errorf("last acceptable second: got %v", err)
	}
	after := last.Add(time.Second)
	if _, err := store.AuthenticateMember(ctx, event("new", after), after); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM auth_events").Scan(&count); err != nil || count != 1 {
		t.Errorf("%d events remain (%v), want only the new one", count, err)
	}
}

func TestLastSeenIsWrittenOncePerMinute(t *testing.T) {
	store, ctx := withUser(t), context.Background()
	for _, step := range []struct{ after, want time.Duration }{{0, 0}, {59 * time.Second, 0}, {60 * time.Second, 60 * time.Second}} {
		now := start.Add(step.after)
		if _, err := store.AuthenticateMember(ctx, event(step.after.String(), now), now); err != nil {
			t.Fatal(err)
		}
		var seen int64
		if err := store.db.QueryRow("SELECT last_seen_at FROM users").Scan(&seen); err != nil || seen != start.Add(step.want).UnixMilli() {
			t.Errorf("after %v: last seen %d (%v)", step.after, seen, err)
		}
	}
}
