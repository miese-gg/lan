package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/miese-gg/lan/hub/internal/nip98"
)

var (
	// ErrReplay means that a signed request was already used once.
	ErrReplay = errors.New("replay")
	// ErrKeyNotActive means that no user currently has this key.
	ErrKeyNotActive = errors.New("key_not_active")
)

// lastSeenStep limits how often a busy user's last-seen time is written.
const lastSeenStep = time.Minute

type User struct {
	ID       string
	PubKey   string
	Nickname string
	Role     string
}

// AuthenticateMember uses up the signed event and returns the user its key belongs to. The
// event stays used even if the key is not active.
func (s *Store) AuthenticateMember(ctx context.Context, event nip98.Event, now time.Time) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if err := useEvent(ctx, tx, event, now); err != nil {
		return User{}, err
	}

	user := User{PubKey: event.PubKey}
	err = tx.QueryRowContext(ctx, `
		SELECT users.id, users.nickname, users.role
		FROM user_keys JOIN users ON users.id = user_keys.user_id
		WHERE user_keys.pubkey = ? AND user_keys.revoked_at IS NULL`, event.PubKey,
	).Scan(&user.ID, &user.Nickname, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		if err := tx.Commit(); err != nil {
			return User{}, err
		}
		return User{}, ErrKeyNotActive
	}
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE users SET last_seen_at = ? WHERE id = ? AND (last_seen_at IS NULL OR last_seen_at <= ?)",
		now.UnixMilli(), user.ID, now.Add(-lastSeenStep).UnixMilli(),
	); err != nil {
		return User{}, err
	}
	return user, tx.Commit()
}

// useEvent records the event ID or returns ErrReplay. IDs are kept until the event is too old
// to be accepted anyway.
func useEvent(ctx context.Context, tx *sql.Tx, event nip98.Event, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM auth_events WHERE created_at < ?", now.Unix()-nip98.Window); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		"INSERT INTO auth_events (event_id, created_at) VALUES (?, ?) ON CONFLICT DO NOTHING", event.ID, event.CreatedAt)
	if err != nil {
		return err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if added == 0 {
		return ErrReplay
	}
	return nil
}
