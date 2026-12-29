package store

import (
	"context"

	"github.com/miese-gg/lan/hub/internal/nickname"
)

// Member is a user as admins see them. PubKey is empty if the key was revoked without a new one.
type Member struct {
	User
	CreatedAt  int64
	LastSeenAt *int64
}

type UserQuery struct {
	Nickname string // part of a nickname, or empty for all
	After    string // ID of the last user on the previous page
	Limit    int
}

// Users returns one page in the order of the IDs, and the ID to continue after, or "" at the end.
func (s *Store) Users(ctx context.Context, query UserQuery) ([]Member, string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, nickname, role, created_at, last_seen_at,
			coalesce((SELECT pubkey FROM user_keys WHERE user_id = users.id AND revoked_at IS NULL), '')
		FROM users WHERE id > ? AND instr(nickname_key, ?) > 0 ORDER BY id LIMIT ?`,
		query.After, nickname.Key(query.Nickname), query.Limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	users := []Member{}
	for rows.Next() {
		var user Member
		if err := rows.Scan(&user.ID, &user.Nickname, &user.Role, &user.CreatedAt, &user.LastSeenAt, &user.PubKey); err != nil {
			return nil, "", err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(users) <= query.Limit {
		return users, "", nil
	}
	users = users[:query.Limit]
	return users, users[query.Limit-1].ID, nil
}
