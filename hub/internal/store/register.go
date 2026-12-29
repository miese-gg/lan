package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/miese-gg/lan/hub/internal/nickname"
	"github.com/miese-gg/lan/hub/internal/nip98"
)

var (
	// ErrInviteRejected means that the code is unknown, used, revoked, or expired.
	ErrInviteRejected = errors.New("invite rejected")
	// ErrAccountConflict means that the nickname or key is already taken.
	ErrAccountConflict = errors.New("nickname or key already taken")
)

type Registration struct {
	UserID     string
	InviteCode string
	Nickname   string
	Ncryptsec  string
}

// Register redeems an invite and creates the account for the key that signed the event. A
// rejected registration uses up the signed event but not the invite.
func (s *Store) Register(ctx context.Context, event nip98.Event, request Registration, now time.Time) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if err := useEvent(ctx, tx, event, now); err != nil {
		return User{}, err
	}
	reject := func(reason error) (User, error) {
		if err := tx.Commit(); err != nil {
			return User{}, err
		}
		return User{}, reason
	}

	// The invite comes first, so that only its holder can find out which nicknames are taken.
	var inviteID, role string
	err = tx.QueryRowContext(ctx,
		"SELECT id, role FROM invites WHERE code_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?",
		hashCode(request.InviteCode), now.UnixMilli()).Scan(&inviteID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return reject(ErrInviteRejected)
	}
	if err != nil {
		return User{}, err
	}
	key := nickname.Key(request.Nickname)
	var taken bool
	if err := tx.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM users WHERE nickname_key = ?) OR EXISTS (SELECT 1 FROM user_keys WHERE pubkey = ?)",
		key, event.PubKey).Scan(&taken); err != nil {
		return User{}, err
	}
	if taken {
		return reject(ErrAccountConflict)
	}

	for _, step := range []struct {
		query string
		args  []any
	}{
		{"INSERT INTO users (id, nickname, nickname_key, role, ncryptsec, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			[]any{request.UserID, request.Nickname, key, role, request.Ncryptsec, now.UnixMilli()}},
		{"INSERT INTO user_keys (pubkey, user_id, activated_at, origin) VALUES (?, ?, ?, 'registration')",
			[]any{event.PubKey, request.UserID, now.UnixMilli()}},
		{"UPDATE invites SET used_at = ?, used_by = ?, code = NULL WHERE id = ?",
			[]any{now.UnixMilli(), request.UserID, inviteID}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return User{}, err
		}
	}
	if role == "admin" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO games (id, title, description_md, tags_json, owner_user_id, created_at)
			VALUES (?, 'miese.gg', '', '[]', ?, ?) ON CONFLICT DO NOTHING`, ClientGameID, request.UserID, now.UnixMilli()); err != nil {
			return User{}, err
		}
	}
	if err := audit(ctx, tx, now, codeHolder, "invite_redeem",
		details{"invite_id": inviteID, "user_id": request.UserID, "role": role}); err != nil {
		return User{}, err
	}
	return User{ID: request.UserID, PubKey: event.PubKey, Nickname: request.Nickname, Role: role}, tx.Commit()
}
