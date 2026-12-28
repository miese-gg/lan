package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// kioskInviteReserve is how long an invite on the kiosk screen must still be valid, so that nobody
// reads a code that expires while they type it.
const kioskInviteReserve = time.Hour

// SetKioskKey makes key the only one that opens the kiosk screen.
func (s *Store) SetKioskKey(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO kiosk (id, key_hash) VALUES (1, ?) ON CONFLICT DO UPDATE SET key_hash = excluded.key_hash", hashCode(key))
	return err
}

func (s *Store) IsKioskKey(ctx context.Context, key string) (valid bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM kiosk WHERE key_hash = ?)", hashCode(key)).Scan(&valid)
	return valid, err
}

// KioskInvite returns the member invite that the kiosk screen shows. It stays the same until it is
// used, revoked, or about to expire; then fresh takes its place.
func (s *Store) KioskInvite(ctx context.Context, fresh NewInvite, now time.Time) (Invite, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback()
	// Only the kiosk creates member invites without a user.
	current, err := scanInvite(tx.QueryRowContext(ctx, inviteColumns+`
		WHERE role = 'member' AND created_by IS NULL AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?
		ORDER BY created_at DESC, id DESC LIMIT 1`, now.UnixMilli(), now.Add(kioskInviteReserve).UnixMilli()))
	if !errors.Is(err, sql.ErrNoRows) {
		return current, err
	}
	created, err := insertInvite(ctx, tx, Host, fresh, now)
	if err != nil {
		return Invite{}, err
	}
	return created, tx.Commit()
}

// Overview is what the kiosk screen shows about the hub.
type Overview struct {
	Members   int
	Games     int
	FreeSpace int64
	Newest    []NewestRelease
}

type NewestRelease struct {
	Title    string
	Version  string
	Nickname string
}

func (s *Store) Overview(ctx context.Context) (Overview, error) {
	var result Overview
	err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM games WHERE yanked_at IS NULL AND id <> ?)`, ClientGameID,
	).Scan(&result.Members, &result.Games)
	if err != nil {
		return Overview{}, err
	}
	if result.FreeSpace, err = s.freeSpace(s.dir); err != nil {
		return Overview{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT games.title, releases.version, users.nickname
		FROM games JOIN users ON users.id = games.owner_user_id JOIN releases ON releases.game_id = games.id
		WHERE games.yanked_at IS NULL AND games.id <> ? AND releases.version_seq =
			(SELECT max(version_seq) FROM releases WHERE game_id = games.id AND yanked_at IS NULL)
		ORDER BY releases.published_at DESC, games.id LIMIT 7`, ClientGameID)
	if err != nil {
		return Overview{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var release NewestRelease
		if err := rows.Scan(&release.Title, &release.Version, &release.Nickname); err != nil {
			return Overview{}, err
		}
		result.Newest = append(result.Newest, release)
	}
	return result, rows.Err()
}
