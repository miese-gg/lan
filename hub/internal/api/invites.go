package api

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

const (
	// DefaultInviteLifetime applies if an admin does not choose one.
	DefaultInviteLifetime = 24 * time.Hour
	minInviteLifetime     = 5 * time.Minute
	maxInviteLifetime     = 7 * 24 * time.Hour
)

var objectIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{12,64}$`)

type invite struct {
	InviteID  string  `json:"invite_id"`
	Role      string  `json:"role"`
	Status    string  `json:"status"`
	Code      *string `json:"code"`
	CreatedBy *string `json:"created_by"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	UsedAt    *string `json:"used_at"`
	UsedBy    *string `json:"used_by"`
	RevokedAt *string `json:"revoked_at"`
}

type inviteList struct {
	Invites   []invite `json:"invites"`
	NextAfter *string  `json:"next_after"`
}

func inviteOf(i store.Invite) invite {
	return invite{
		InviteID: i.ID, Role: i.Role, Status: i.Status, Code: orNull(i.Code), CreatedBy: orNull(i.CreatedBy),
		CreatedAt: timestamp(i.CreatedAt), ExpiresAt: timestamp(i.ExpiresAt),
		UsedAt: timestampOrNull(i.UsedAt), UsedBy: orNull(i.UsedBy), RevokedAt: timestampOrNull(i.RevokedAt),
	}
}

func parseInviteRequest(body []byte) (role string, lifetime time.Duration, ok bool) {
	object, err := strictjson.Object(body, []string{"role"}, []string{"expires_in_seconds"})
	if err != nil {
		return "", 0, false
	}
	role, _ = object["role"].(string)
	lifetime = DefaultInviteLifetime
	if value, exists := object["expires_in_seconds"]; exists {
		seconds, valid := strictjson.Integer(value)
		if !valid || seconds > int64(maxInviteLifetime/time.Second) {
			return "", 0, false
		}
		lifetime = time.Duration(seconds) * time.Second
	}
	return role, lifetime, (role == "member" || role == "admin") && lifetime >= minInviteLifetime
}

func (s *server) createInvite(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	role, lifetime, ok := parseInviteRequest(body)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	created, err := s.store.CreateInvite(r.Context(), store.Desktop(user.ID),
		store.NewInvite{ID: NewID("invite"), Code: NewInviteCode(), Role: role, Lifetime: lifetime}, s.now())
	if err != nil {
		s.unavailable(w, r, "admin_unavailable", err)
		return
	}
	s.writeJSON(w, http.StatusCreated, inviteOf(created))
}

func (s *server) listInvites(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	query, ok := parseInviteQuery(r.URL.RawQuery)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	invites, next, err := s.store.Invites(r.Context(), query, s.now())
	if errors.Is(err, store.ErrUnknownCursor) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err != nil {
		s.unavailable(w, r, "admin_unavailable", err)
		return
	}
	list := inviteList{Invites: []invite{}, NextAfter: orNull(next)}
	for _, item := range invites {
		list.Invites = append(list.Invites, inviteOf(item))
	}
	s.writeJSON(w, http.StatusOK, list)
}

func parseInviteQuery(raw string) (query store.InviteQuery, ok bool) {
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
		case "status":
			query.Status = value
			ok = slices.Contains([]string{"open", "used", "revoked", "expired"}, value)
		case "after":
			query.After = value
			ok = objectIDPattern.MatchString(value)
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

func (s *server) revokeInvite(w http.ResponseWriter, r *http.Request, user store.User, _ []byte) {
	id := r.PathValue("invite_id")
	if !objectIDPattern.MatchString(id) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	revoked, err := s.store.RevokeInvite(r.Context(), store.Desktop(user.ID), id, s.now())
	switch {
	case errors.Is(err, store.ErrInviteNotFound):
		s.writeError(w, http.StatusNotFound, "invite_not_found")
	case errors.Is(err, store.ErrCodeAlreadyUsed):
		s.writeError(w, http.StatusConflict, "code_already_used")
	case err != nil:
		s.unavailable(w, r, "admin_unavailable", err)
	default:
		s.writeJSON(w, http.StatusOK, inviteOf(revoked))
	}
}

func timestamp(milliseconds int64) string {
	return time.UnixMilli(milliseconds).UTC().Format(time.RFC3339Nano)
}

func timestampOrNull(milliseconds *int64) *string {
	if milliseconds == nil {
		return nil
	}
	return orNull(timestamp(*milliseconds))
}

func orNull(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
