package store

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miese-gg/lan/hub/internal/nip98"
)

func readVectors(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func (s *Store) mustExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

type auditRow struct {
	Action, ActorType, ActorUserID, Via string
	Details                             map[string]any
}

func auditRows(t *testing.T, s *Store) []auditRow {
	t.Helper()
	rows, err := s.db.Query("SELECT action, actor_type, coalesce(actor_user_id, ''), coalesce(via, ''), details_json FROM audit_log ORDER BY seq")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := []auditRow{}
	for rows.Next() {
		var row auditRow
		var text string
		if err := rows.Scan(&row.Action, &row.ActorType, &row.ActorUserID, &row.Via, &text); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(text), &row.Details); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

// TestSharedInviteVectors runs the cases that need neither the panel nor recovery codes,
// which do not exist yet. Vector times are in seconds.
func TestSharedInviteVectors(t *testing.T) {
	type operation struct {
		Action, Via, Role, ID, Code, Status, After string
		UserID                                     string `json:"user_id"`
		ExpiresIn                                  *int64 `json:"expires_in_seconds"`
		Limit                                      *int
		Now                                        int64
		Authenticated                              *bool
		CommitOK                                   *bool `json:"commit_ok"`
	}
	var file struct {
		Fixtures struct {
			Users   map[string]struct{ Nickname, Role string }
			Invites map[string]struct {
				Role      string
				Code      *string
				CodeHash  string `json:"code_hash"`
				CreatedAt int64  `json:"created_at"`
				ExpiresAt int64  `json:"expires_at"`
				UsedAt    *int64 `json:"used_at"`
				RevokedAt *int64 `json:"revoked_at"`
			}
		}
		Cases []struct {
			Name       string
			Operations []operation
			Expected   []struct {
				Status    int
				Reason    string
				Role      string
				Code      *string
				ExpiresAt *int64  `json:"expires_at"`
				RevokedAt *int64  `json:"revoked_at"`
				NextAfter *string `json:"next_after"`
				Invites   []struct {
					ID, Status string
					Code       *string
				}
			}
			Final struct {
				OpenInvites []string `json:"open_invites"`
				Audit       []struct {
					Action, Subject string
					Actor           *string
				}
			}
		}
	}
	readVectors(t, "admin-codes-state-v1.json", &file)

	supported := func(o operation) bool {
		if o.CommitOK != nil && !*o.CommitOK || o.Authenticated != nil && !*o.Authenticated {
			return false
		}
		if o.Via != "" && (o.Via != "desktop" || file.Fixtures.Users[o.UserID].Role != "admin") {
			return false
		}
		return slices.Contains([]string{"create_invite", "list_invites", "revoke_invite", "redeem_invite", "host_create_admin"}, o.Action)
	}
	at := func(seconds int64) time.Time { return time.Unix(seconds, 0) }
	ms := func(seconds *int64) any {
		if seconds == nil {
			return nil
		}
		return *seconds * 1000
	}
	tested := 0
	for _, test := range file.Cases {
		if slices.ContainsFunc(test.Operations, func(o operation) bool { return !supported(o) }) {
			continue
		}
		tested++
		t.Run(test.Name, func(t *testing.T) {
			ctx, store := context.Background(), mustOpen(t, t.TempDir())
			for id, user := range file.Fixtures.Users {
				store.mustExec(t, "INSERT INTO users VALUES (?, ?, ?, ?, 'x', 1, NULL)", id, user.Nickname, id, user.Role)
			}
			for id, i := range file.Fixtures.Invites {
				// The hub forgets a readable code once the invite is used or revoked.
				if i.UsedAt != nil || i.RevokedAt != nil {
					i.Code = nil
				}
				store.mustExec(t, "INSERT INTO invites VALUES (?, ?, ?, ?, NULL, ?, ?, ?, NULL, ?)",
					id, i.Role, i.CodeHash, i.Code, i.CreatedAt*1000, i.ExpiresAt*1000, ms(i.UsedAt), ms(i.RevokedAt))
			}
			var last time.Time
			for index, o := range test.Operations {
				want, now := test.Expected[index], at(o.Now)
				if now.After(last) {
					last = now
				}
				reason := "ok"
				var err error
				switch o.Action {
				case "create_invite", "host_create_admin":
					actor, role, lifetime := Desktop(o.UserID), o.Role, 24*time.Hour
					if o.Action == "host_create_admin" {
						actor, role = Host, "admin"
					}
					if o.ExpiresIn != nil {
						lifetime = time.Duration(*o.ExpiresIn) * time.Second
					}
					var created Invite
					created, err = store.CreateInvite(ctx, actor, NewInvite{o.ID, o.Code, role, lifetime}, now)
					if err == nil && (created.Code != *want.Code || created.ExpiresAt != *want.ExpiresAt*1000 || created.Status != "open") {
						t.Errorf("created %+v", created)
					}
				case "list_invites":
					query := InviteQuery{Status: o.Status, After: o.After, Limit: 50}
					if o.Limit != nil {
						query.Limit = *o.Limit
					}
					var page []Invite
					var next string
					page, next, err = store.Invites(ctx, query, now)
					if (want.NextAfter == nil) != (next == "") || want.NextAfter != nil && next != *want.NextAfter || len(page) != len(want.Invites) {
						t.Fatalf("page %+v, next %q", page, next)
					}
					for i, expected := range want.Invites {
						code := ""
						if expected.Code != nil {
							code = *expected.Code
						}
						if page[i].ID != expected.ID || page[i].Status != expected.Status || page[i].Code != code {
							t.Errorf("entry %d is %+v, want %+v", i, page[i], expected)
						}
					}
				case "revoke_invite":
					var revoked Invite
					revoked, err = store.RevokeInvite(ctx, Desktop(o.UserID), o.ID, now)
					if err == nil && *revoked.RevokedAt != *want.RevokedAt*1000 {
						t.Errorf("revoked at %d", *revoked.RevokedAt)
					}
				case "redeem_invite":
					id := string(rune('a' + index))
					var user User
					user, err = store.Register(ctx, nip98.Event{ID: id, PubKey: strings.Repeat(id, 64), CreatedAt: o.Now},
						Registration{"user_new_" + id, o.Code, "new-" + id, "x"}, now)
					if err == nil && user.Role != want.Role {
						t.Errorf("role %s", user.Role)
					}
				}
				for known, label := range map[error]string{ErrInviteNotFound: "invite_not_found", ErrCodeAlreadyUsed: "code_already_used", ErrInviteRejected: "code_rejected"} {
					if errors.Is(err, known) {
						reason, err = label, nil
					}
				}
				if err != nil || reason != want.Reason {
					t.Errorf("operation %d: got %s (%v), want %s", index+1, reason, err, want.Reason)
				}
			}

			open := []string{}
			page, _, err := store.Invites(ctx, InviteQuery{Status: "open", Limit: 100}, last)
			if err != nil {
				t.Fatal(err)
			}
			for _, invite := range page {
				open = append(open, invite.ID)
			}
			slices.Sort(open)
			if !slices.Equal(open, test.Final.OpenInvites) {
				t.Errorf("open invites %v, want %v", open, test.Final.OpenInvites)
			}
			rows := auditRows(t, store)
			if len(rows) != len(test.Final.Audit) {
				t.Fatalf("audit %+v, want %+v", rows, test.Final.Audit)
			}
			for index, want := range test.Final.Audit {
				actor := ""
				if want.Actor != nil {
					actor = *want.Actor
				}
				if row := rows[index]; row.Action != want.Action || row.Details["invite_id"] != want.Subject || row.ActorUserID != actor {
					t.Errorf("audit entry %+v, want %+v", row, want)
				}
			}
		})
	}
	if tested < 8 {
		t.Errorf("only %d cases were tested", tested)
	}
}

const testInvite = "TEST-CODE-0001"

func withInvite(t *testing.T, role string) *Store {
	t.Helper()
	store := mustOpen(t, t.TempDir())
	if _, err := store.CreateInvite(context.Background(), Host, NewInvite{"invite_1", testInvite, role, time.Hour}, start); err != nil {
		t.Fatal(err)
	}
	return store
}

func newcomer(id, name string) (nip98.Event, Registration) {
	return nip98.Event{ID: "event-" + id, PubKey: strings.Repeat(id, 64), CreatedAt: start.Unix()},
		Registration{UserID: "user_" + id, InviteCode: testInvite, Nickname: name, Ncryptsec: "backup-" + id}
}

func TestRegister(t *testing.T) {
	ctx, store := context.Background(), withInvite(t, "admin")
	event, request := newcomer("a", "Flo")
	user, err := store.Register(ctx, event, request, start)
	if want := (User{"user_a", event.PubKey, "Flo", "admin"}); err != nil || user != want {
		t.Fatalf("got %+v, %v", user, err)
	}
	again := event
	again.ID = "event-later"
	if found, err := store.AuthenticateMember(ctx, again, start); err != nil || found != user {
		t.Errorf("signed in as %+v, %v", found, err)
	}
	if _, err := store.Register(ctx, event, request, start); !errors.Is(err, ErrReplay) {
		t.Errorf("replay: got %v", err)
	}
}

func TestConflictKeepsInvite(t *testing.T) {
	ctx, store := context.Background(), withInvite(t, "member")
	store.mustExec(t, "INSERT INTO users VALUES ('user_old', 'Flö', 'flö', 'member', 'x', 1, NULL)")
	// A key stays taken even after it was replaced.
	store.mustExec(t, "INSERT INTO user_keys VALUES (?, 'user_old', 1, 2, 'registration', NULL, NULL)", strings.Repeat("a", 64))

	oldKey, request := newcomer("a", "anni")
	if _, err := store.Register(ctx, oldKey, request, start); !errors.Is(err, ErrAccountConflict) {
		t.Errorf("used key: got %v", err)
	}
	if _, err := store.Register(ctx, oldKey, request, start); !errors.Is(err, ErrReplay) {
		t.Errorf("rejected request can be repeated: %v", err)
	}
	event, request := newcomer("b", "FLO\u0308")
	if _, err := store.Register(ctx, event, request, start); !errors.Is(err, ErrAccountConflict) {
		t.Errorf("used nickname: got %v", err)
	}
	// Without a valid invite, nobody learns that the nickname is taken.
	event.ID, request.InviteCode = "event-c", "WRONG-CODE"
	if _, err := store.Register(ctx, event, request, start); !errors.Is(err, ErrInviteRejected) {
		t.Errorf("wrong invite: got %v", err)
	}
	event, request = newcomer("d", "anni")
	if _, err := store.Register(ctx, event, request, start); err != nil {
		t.Errorf("the invite was lost: %v", err)
	}
}

func TestSimultaneousRegistration(t *testing.T) {
	store := withInvite(t, "member")
	var created atomic.Int32
	var group sync.WaitGroup
	for index := range 8 {
		group.Go(func() {
			event, request := newcomer(string(rune('a'+index)), "name-"+string(rune('a'+index)))
			_, err := store.Register(context.Background(), event, request, start)
			if err == nil {
				created.Add(1)
			} else if !errors.Is(err, ErrInviteRejected) {
				t.Error(err)
			}
		})
	}
	group.Wait()
	var users int
	if err := store.db.QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil || users != 1 || created.Load() != 1 {
		t.Errorf("%d users, %d successes (%v)", users, created.Load(), err)
	}
}

func TestFailedAuditUndoesChange(t *testing.T) {
	ctx, store := context.Background(), withInvite(t, "member")
	store.mustExec(t, "CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
	event, request := newcomer("a", "Flo")
	if _, err := store.Register(ctx, event, request, start); err == nil {
		t.Error("registered without audit entry")
	}
	if _, err := store.CreateInvite(ctx, Host, NewInvite{"invite_2", "OTHER-CODE", "member", time.Hour}, start); err == nil {
		t.Error("created without audit entry")
	}
	if _, err := store.RevokeInvite(ctx, Desktop("user_1"), "invite_1", start); err == nil {
		t.Error("revoked without audit entry")
	}
	store.mustExec(t, "DROP TRIGGER broken")
	page, _, err := store.Invites(ctx, InviteQuery{Limit: 10}, start)
	if err != nil || len(page) != 1 || page[0].Status != "open" {
		t.Errorf("invites %+v, %v", page, err)
	}
	// Nothing was saved, so the same signed request still works.
	if _, err := store.Register(ctx, event, request, start); err != nil {
		t.Error(err)
	}
}

func TestSecretsAreNotStored(t *testing.T) {
	ctx, store := context.Background(), withInvite(t, "admin")
	var readable *string
	if err := store.db.QueryRow("SELECT code FROM invites").Scan(&readable); err != nil || readable != nil {
		t.Errorf("admin code is readable: %v, %v", readable, err)
	}
	if _, err := store.CreateInvite(ctx, Host, NewInvite{"invite_2", "MEMBER-CODE", "member", time.Hour}, start); err != nil {
		t.Fatal(err)
	}
	event, request := newcomer("a", "Flo")
	request.InviteCode = "MEMBER-CODE"
	if _, err := store.Register(ctx, event, request, start); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow("SELECT code FROM invites WHERE id = 'invite_2'").Scan(&readable); err != nil || readable != nil {
		t.Errorf("used code is still readable: %v, %v", readable, err)
	}
	for _, row := range auditRows(t, store) {
		for _, value := range row.Details {
			if text, _ := value.(string); strings.Contains(text, "CODE") || strings.Contains(text, "backup") {
				t.Errorf("secret in audit entry %+v", row)
			}
		}
	}
}

// TestAuditEntriesMatchSpec compares the fields of real entries with the shared examples.
func TestAuditEntriesMatchSpec(t *testing.T) {
	var file struct {
		Entries []struct {
			Action    string
			ActorType string `json:"actor_type"`
			Details   map[string]any
		}
	}
	readVectors(t, "audit-log-v1.json", &file)
	ctx, store := context.Background(), withInvite(t, "admin")
	event, request := newcomer("a", "Flo")
	admin, err := store.Register(ctx, event, request, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateInvite(ctx, Desktop(admin.ID), NewInvite{"invite_2", "OTHER-CODE", "member", time.Hour}, start); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RevokeInvite(ctx, Desktop(admin.ID), "invite_2", start); err != nil {
		t.Fatal(err)
	}
	rows := auditRows(t, store)
	if len(rows) != 4 {
		t.Fatalf("%d entries", len(rows))
	}
	fields := func(object map[string]any) []string { return slices.Sorted(maps.Keys(object)) }
	for _, row := range rows {
		found := false
		for _, example := range file.Entries {
			found = found || example.Action == row.Action && example.ActorType == row.ActorType &&
				reflect.DeepEqual(fields(example.Details), fields(row.Details))
		}
		if !found {
			t.Errorf("no shared example matches %+v", row)
		}
	}
	for _, query := range []string{"UPDATE audit_log SET action = 'x'", "DELETE FROM audit_log"} {
		if _, err := store.db.Exec(query); err == nil {
			t.Errorf("allowed: %s", query)
		}
	}
}

func TestInvitePagesWithEqualTimes(t *testing.T) {
	ctx, store := context.Background(), mustOpen(t, t.TempDir())
	for _, id := range []string{"b", "d", "a", "c"} {
		if _, err := store.CreateInvite(ctx, Host, NewInvite{id, "code-" + id, "member", time.Hour}, start); err != nil {
			t.Fatal(err)
		}
	}
	seen, after := "", ""
	for {
		page, next, err := store.Invites(ctx, InviteQuery{After: after, Limit: 2}, start)
		if err != nil {
			t.Fatal(err)
		}
		for _, invite := range page {
			seen += invite.ID
		}
		if after = next; next == "" {
			break
		}
	}
	if seen != "dcba" {
		t.Errorf("order %s", seen)
	}
	if _, _, err := store.Invites(ctx, InviteQuery{After: "missing", Limit: 2}, start); !errors.Is(err, ErrUnknownCursor) {
		t.Errorf("unknown position: %v", err)
	}
}
