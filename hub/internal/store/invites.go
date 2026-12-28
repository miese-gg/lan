package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

var (
	ErrInviteNotFound  = errors.New("invite not found")
	ErrCodeAlreadyUsed = errors.New("code already used")
	// ErrUnknownCursor means that a page was requested after an entry that does not exist.
	ErrUnknownCursor = errors.New("unknown page position")
)

type NewInvite struct {
	ID       string
	Code     string
	Role     string
	Lifetime time.Duration
}

// Invite holds times in Unix milliseconds. Empty strings and nil times mean "none".
type Invite struct {
	ID        string
	Role      string
	Status    string
	Code      string
	CreatedBy string
	CreatedAt int64
	ExpiresAt int64
	UsedAt    *int64
	UsedBy    string
	RevokedAt *int64
}

type InviteQuery struct {
	Status string // empty for all
	After  string // ID of the last invite on the previous page
	Limit  int
}

// inviteColumns needs the current time as its first argument.
const inviteColumns = `
	SELECT id, role,
		CASE WHEN used_at IS NOT NULL THEN 'used' WHEN revoked_at IS NOT NULL THEN 'revoked'
			WHEN expires_at <= ? THEN 'expired' ELSE 'open' END AS status,
		coalesce(code, ''), coalesce(created_by, ''), created_at, expires_at, used_at, coalesce(used_by, ''), revoked_at
	FROM invites`

func scanInvite(row interface{ Scan(...any) error }) (Invite, error) {
	var i Invite
	err := row.Scan(&i.ID, &i.Role, &i.Status, &i.Code, &i.CreatedBy, &i.CreatedAt, &i.ExpiresAt, &i.UsedAt, &i.UsedBy, &i.RevokedAt)
	if i.Status != "open" {
		i.Code = ""
	}
	return i, err
}

// CreateInvite returns the stored invite together with its code, also for an admin invite.
func (s *Store) CreateInvite(ctx context.Context, actor Actor, invite NewInvite, now time.Time) (Invite, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback()
	created, err := insertInvite(ctx, tx, actor, invite, now)
	if err != nil {
		return Invite{}, err
	}
	return created, tx.Commit()
}

func insertInvite(ctx context.Context, tx *sql.Tx, actor Actor, invite NewInvite, now time.Time) (Invite, error) {
	var readable any
	if invite.Role == "member" {
		readable = invite.Code
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO invites (id, role, code_hash, code, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		invite.ID, invite.Role, hashCode(invite.Code), readable, nullable(actor.userID), now.UnixMilli(), now.Add(invite.Lifetime).UnixMilli(),
	); err != nil {
		return Invite{}, err
	}
	if err := audit(ctx, tx, now, actor, "invite_create", details{"invite_id": invite.ID, "role": invite.Role}); err != nil {
		return Invite{}, err
	}
	created, err := scanInvite(tx.QueryRowContext(ctx, inviteColumns+" WHERE id = ?", now.UnixMilli(), invite.ID))
	if err != nil {
		return Invite{}, err
	}
	created.Code = invite.Code
	return created, nil
}

// Invites returns one page, newest first, and the ID to continue after, or "" at the end.
func (s *Store) Invites(ctx context.Context, query InviteQuery, now time.Time) ([]Invite, string, error) {
	// Without a cursor, start above every possible entry.
	createdAt := int64(1<<63 - 1)
	if query.After != "" {
		err := s.db.QueryRowContext(ctx, "SELECT created_at FROM invites WHERE id = ?", query.After).Scan(&createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ErrUnknownCursor
		}
		if err != nil {
			return nil, "", err
		}
	}
	rows, err := s.db.QueryContext(ctx, inviteColumns+`
		WHERE (created_at, id) < (?, ?) AND ? IN ('', status)
		ORDER BY created_at DESC, id DESC LIMIT ?`,
		now.UnixMilli(), createdAt, query.After, query.Status, query.Limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	invites := []Invite{}
	for rows.Next() {
		invite, err := scanInvite(rows)
		if err != nil {
			return nil, "", err
		}
		invites = append(invites, invite)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(invites) <= query.Limit {
		return invites, "", nil
	}
	invites = invites[:query.Limit]
	return invites, invites[query.Limit-1].ID, nil
}

// RevokeInvite may be repeated; the first time stays.
func (s *Store) RevokeInvite(ctx context.Context, actor Actor, id string, now time.Time) (Invite, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Invite{}, err
	}
	defer tx.Rollback()
	read := func() (Invite, error) {
		return scanInvite(tx.QueryRowContext(ctx, inviteColumns+" WHERE id = ?", now.UnixMilli(), id))
	}
	invite, err := read()
	if errors.Is(err, sql.ErrNoRows) {
		return Invite{}, ErrInviteNotFound
	}
	if err != nil {
		return Invite{}, err
	}
	switch invite.Status {
	case "used":
		return Invite{}, ErrCodeAlreadyUsed
	case "revoked":
		return invite, nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE invites SET revoked_at = ?, code = NULL WHERE id = ?", now.UnixMilli(), id); err != nil {
		return Invite{}, err
	}
	if err := audit(ctx, tx, now, actor, "invite_revoke", details{"invite_id": id}); err != nil {
		return Invite{}, err
	}
	if invite, err = read(); err != nil {
		return Invite{}, err
	}
	return invite, tx.Commit()
}

// hashCode is enough for codes because they are long random values, unlike passwords.
func hashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}
