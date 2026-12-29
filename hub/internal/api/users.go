package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/miese-gg/lan/hub/internal/store"
)

var userIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

type adminUser struct {
	UserID       string  `json:"user_id"`
	Nickname     string  `json:"nickname"`
	Role         string  `json:"role"`
	ActivePubkey *string `json:"active_pubkey"`
	CreatedAt    string  `json:"created_at"`
	LastSeenAt   *string `json:"last_seen_at"`
}

type adminUserList struct {
	Users     []adminUser `json:"users"`
	NextAfter *string     `json:"next_after"`
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	query, ok := parseUserQuery(r.URL.RawQuery)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	users, next, err := s.store.Users(r.Context(), query)
	if err != nil {
		s.unavailable(w, r, "admin_unavailable", err)
		return
	}
	list := adminUserList{Users: []adminUser{}, NextAfter: orNull(next)}
	for _, user := range users {
		list.Users = append(list.Users, adminUser{
			UserID: user.ID, Nickname: user.Nickname, Role: user.Role, ActivePubkey: orNull(user.PubKey),
			CreatedAt: timestamp(user.CreatedAt), LastSeenAt: timestampOrNull(user.LastSeenAt),
		})
	}
	s.writeJSON(w, http.StatusOK, list)
}

func parseUserQuery(raw string) (query store.UserQuery, ok bool) {
	query.Limit = 50
	values, err := url.ParseQuery(raw)
	if err != nil {
		return query, false
	}
	for name, given := range values {
		if len(given) != 1 {
			return query, false
		}
		value := given[0]
		switch name {
		case "q":
			query.Nickname = value
			length := utf8.RuneCountInString(value)
			ok = utf8.ValidString(value) && length >= 1 && length <= 32
		case "after":
			query.After = value
			ok = userIDPattern.MatchString(value)
		case "limit":
			query.Limit, err = strconv.Atoi(value)
			ok = err == nil && query.Limit >= 1 && query.Limit <= 100
		default:
			ok = true // Later versions may add parameters.
		}
		if !ok {
			return query, false
		}
	}
	return query, true
}
