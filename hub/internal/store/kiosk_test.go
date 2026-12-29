package store

import (
	"context"
	"testing"
	"time"
)

func TestKioskKey(t *testing.T) {
	ctx, store := context.Background(), mustOpen(t, t.TempDir())
	check := func(key string, want bool) {
		t.Helper()
		if valid, err := store.IsKioskKey(ctx, key); err != nil || valid != want {
			t.Errorf("%q: got %t, %v", key, valid, err)
		}
	}
	check("", false)
	for _, key := range []string{"first", "second"} {
		if err := store.SetKioskKey(ctx, key); err != nil {
			t.Fatal(err)
		}
		check(key, true)
	}
	check("first", false)
	check("", false)
}

func TestKioskInvite(t *testing.T) {
	ctx, store := context.Background(), withInvite(t, "admin")
	next := 0
	show := func(now time.Time, want string) {
		t.Helper()
		next++
		id := string(rune('a' + next))
		invite, err := store.KioskInvite(ctx, NewInvite{"invite_" + id, "KIOSK-" + id, "member", 24 * time.Hour}, now)
		if err != nil || invite.Code != "KIOSK-"+want || invite.Status != "open" || invite.Role != "member" {
			t.Errorf("got %+v, %v, want code %s", invite, err, want)
		}
	}
	show(start, "b")
	show(start.Add(time.Hour), "b")
	store.mustExec(t, "UPDATE invites SET revoked_at = 1, code = NULL WHERE id = 'invite_b'")
	show(start.Add(time.Hour), "d")

	// An admin's own invites are not for everyone in the room.
	event, request := newcomer("a", "Flo")
	admin, err := store.Register(ctx, event, request, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateInvite(ctx, Desktop(admin.ID), NewInvite{"invite_own", "OWN-CODE", "member", 48 * time.Hour}, start.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	show(start.Add(3*time.Hour), "d")
	// Replaced an hour before it expires, but it still works until then.
	show(start.Add(24*time.Hour+time.Minute), "f")
	created := 0
	for _, row := range auditRows(t, store) {
		if row.Action == "invite_create" && row.ActorType == "host" && row.Details["role"] == "member" {
			created++
		}
	}
	if created != 3 {
		t.Errorf("%d audit entries", created)
	}
}
