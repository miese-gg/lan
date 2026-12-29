package store

import (
	"slices"
	"testing"

	"github.com/miese-gg/lan/hub/internal/nickname"
)

// TestSharedUserListVectors ignores how a request arrives, because the list is the same.
func TestSharedUserListVectors(t *testing.T) {
	var file struct {
		Fixtures struct {
			Users map[string]struct{ Nickname, Role string }
		}
		Cases []struct {
			Name       string
			Operations []struct {
				Action, After, Q string
				Limit            *int
			}
			Expected []struct {
				IDs       []string
				NextAfter *string `json:"next_after"`
			}
		}
	}
	readVectors(t, "admin-codes-state-v1.json", &file)
	store := mustOpen(t, t.TempDir())
	for id, user := range file.Fixtures.Users {
		store.mustExec(t, "INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", id, user.Nickname, nickname.Key(user.Nickname), user.Role)
	}
	tested := 0
	for _, test := range file.Cases {
		if test.Name != "valid-list-users" {
			continue
		}
		for index, o := range test.Operations {
			tested++
			query := UserQuery{Nickname: o.Q, After: o.After, Limit: 50}
			if o.Limit != nil {
				query.Limit = *o.Limit
			}
			page, next, err := store.Users(t.Context(), query)
			if err != nil {
				t.Fatal(err)
			}
			ids := []string{}
			for _, user := range page {
				ids = append(ids, user.ID)
			}
			want, wantNext := test.Expected[index], ""
			if want.NextAfter != nil {
				wantNext = *want.NextAfter
			}
			if !slices.Equal(ids, want.IDs) || next != wantNext {
				t.Errorf("operation %d: got %v, next %q; want %v, next %q", index+1, ids, next, want.IDs, wantNext)
			}
		}
	}
	if tested == 0 {
		t.Error("no cases")
	}
	// The search is literal: these are no placeholders.
	for _, text := range []string{"%", "_", "*"} {
		if page, _, err := store.Users(t.Context(), UserQuery{Nickname: text, Limit: 50}); err != nil || len(page) != 0 {
			t.Errorf("%s: got %v, %v", text, page, err)
		}
	}
}

func TestUsersShowOnlyTheCurrentKey(t *testing.T) {
	store := mustOpen(t, t.TempDir())
	store.mustExec(t, "INSERT INTO users VALUES ('user_a', 'a', 'a', 'member', 'x', 1, 2), ('user_b', 'b', 'b', 'admin', 'x', 1, NULL)")
	key := func(letter string) string { return string(slices.Repeat([]byte(letter), 64)) }
	store.mustExec(t, "INSERT INTO user_keys (pubkey, user_id, activated_at, revoked_at, origin) VALUES (?, 'user_a', 1, 2, 'registration'), (?, 'user_a', 2, NULL, 'recovery'), (?, 'user_b', 1, 2, 'registration')",
		key("1"), key("2"), key("3"))
	page, _, err := store.Users(t.Context(), UserQuery{Limit: 50})
	if err != nil || len(page) != 2 {
		t.Fatalf("got %v, %v", page, err)
	}
	if page[0].PubKey != key("2") || *page[0].LastSeenAt != 2 || page[1].PubKey != "" || page[1].LastSeenAt != nil {
		t.Errorf("got %+v", page)
	}
}
