package api

import (
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/miesegg/hub/internal/nip98"
	"github.com/miesegg/hub/internal/store"
)

// maxJSONBody is far more than any small API request needs. Uploads and manifests will have
// their own limits.
const maxJSONBody = 64 << 10

var errBodyTooLarge = errors.New("request body is too large")

// memberHandler receives the authenticated user and the verified request body.
type memberHandler func(w http.ResponseWriter, r *http.Request, user store.User, body []byte)

// member lets only requests signed by an active key through. unavailable is the error that the
// route reports if the database fails.
func (s *server) member(unavailable string, next memberHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, body, err := s.authenticateMember(r)
		var reason nip98.Reason
		switch {
		case err == nil:
			next(w, r, user, body)
		case errors.As(err, &reason), errors.Is(err, store.ErrReplay), errors.Is(err, store.ErrKeyNotActive):
			// The reason helps the operator, for example with a wrong clock. Clients don't get it.
			s.log.Info("sign-in rejected", "path", r.URL.Path, "reason", err)
			s.writeError(w, http.StatusUnauthorized, "authentication_required")
		case errors.Is(err, errBodyTooLarge):
			s.writeError(w, http.StatusBadRequest, "invalid_request")
		default:
			s.unavailable(w, r, unavailable, err)
		}
	}
}

// admin additionally requires that the user is an admin right now.
func (s *server) admin(next memberHandler) http.HandlerFunc {
	return s.member("admin_unavailable", func(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
		if user.Role != "admin" {
			s.writeError(w, http.StatusForbidden, "admin_required")
			return
		}
		next(w, r, user, body)
	})
}

func (s *server) authenticateMember(r *http.Request) (store.User, []byte, error) {
	body, err := readBody(r)
	if err != nil {
		return store.User{}, nil, err
	}
	event, err := s.verifySignature(r, body)
	if err != nil {
		return store.User{}, nil, err
	}
	user, err := s.store.AuthenticateMember(r.Context(), event, s.now())
	return user, body, err
}

func readBody(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody+1))
	if err == nil && len(body) > maxJSONBody {
		err = errBodyTooLarge
	}
	return body, err
}

// verifySignature checks everything about a signed request that needs no database.
func (s *server) verifySignature(r *http.Request, body []byte) (nip98.Event, error) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return nip98.Event{}, nip98.InvalidHeader
	}
	event, err := nip98.Parse(headers[0])
	if err != nil {
		return nip98.Event{}, err
	}
	// Without a length header there is no body. HTTP libraries send "Content-Length: 0" both
	// for no body and for an empty one, so that case follows what the client signed.
	hasLength := r.Header.Get("Content-Length") != "" || len(r.TransferEncoding) > 0
	var hash *[sha256.Size]byte
	if len(body) > 0 || (hasLength && event.HasPayload()) {
		sum := sha256.Sum256(body)
		hash = &sum
	}
	// The raw target keeps the exact spelling that the client signed.
	if !strings.HasPrefix(r.RequestURI, "/") {
		return nip98.Event{}, nip98.URLMismatch
	}
	return event, event.CheckRequest(s.now(), r.Method, s.config.PublicURL+r.RequestURI, hash)
}

// unavailable reports a failure that is not the client's fault.
func (s *server) unavailable(w http.ResponseWriter, r *http.Request, code string, err error) {
	if r.Context().Err() != nil {
		return // The client is gone.
	}
	s.log.Error("request failed", "path", r.URL.Path, "error", err)
	s.writeError(w, http.StatusServiceUnavailable, code)
}

type identity struct {
	UserID       string `json:"user_id"`
	ActivePubkey string `json:"active_pubkey"`
	Nickname     string `json:"nickname"`
	Role         string `json:"role"`
}

func identityOf(user store.User) identity {
	return identity{user.ID, user.PubKey, user.Nickname, user.Role}
}

func (s *server) getCurrentIdentity(w http.ResponseWriter, _ *http.Request, user store.User, _ []byte) {
	s.writeJSON(w, http.StatusOK, identityOf(user))
}
