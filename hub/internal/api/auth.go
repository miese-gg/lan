package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/miese-gg/lan/hub/internal/nip98"
	"github.com/miese-gg/lan/hub/internal/store"
)

const (
	// smallBody is far more than an ordinary API request needs.
	smallBody = 64 << 10
	// gameBody allows the longest description even if every character is escaped.
	gameBody = 1 << 20
	// publicationBody allows the longest manifest, in which every quotation mark is escaped.
	publicationBody = 3 * maxManifest
)

var errBodyTooLarge = errors.New("request body is too large")

// memberHandler receives the authenticated user and the verified request body.
type memberHandler func(w http.ResponseWriter, r *http.Request, user store.User, body []byte)

// member lets only requests signed by an active key through. unavailable is the error that the
// route reports if the database fails, and limit is the largest accepted body.
func (s *server) member(unavailable string, limit int64, next memberHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, body, err := s.authenticateMember(r, limit)
		if err != nil {
			s.signInFailed(w, r, unavailable, err)
			return
		}
		next(w, r, user, body)
	}
}

func (s *server) signInFailed(w http.ResponseWriter, r *http.Request, unavailable string, err error) {
	var reason nip98.Reason
	switch {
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

// memberFirst signs in before it reads the body, so that strangers cannot make the hub hold
// large bodies in memory.
func (s *server) memberFirst(unavailable string, limit int64, next memberHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, signedHash, err := s.authenticateTarget(r)
		var body []byte
		if err == nil {
			body, err = readBody(r, limit)
		}
		if sum := sha256.Sum256(body); err == nil && hex.EncodeToString(sum[:]) != signedHash {
			err = nip98.PayloadMismatch
		}
		if err != nil {
			s.signInFailed(w, r, unavailable, err)
			return
		}
		next(w, r, user, body)
	}
}

// authenticateTarget checks everything except the body, whose signed hash it returns. The
// caller must compare that hash with the bytes it receives.
func (s *server) authenticateTarget(r *http.Request) (store.User, string, error) {
	event, err := s.parseSigned(r)
	if err != nil {
		return store.User{}, "", err
	}
	signedHash, err := event.CheckTarget(s.now(), r.Method, s.config.PublicURL+r.RequestURI)
	if err == nil && signedHash == "" {
		err = nip98.MissingPayload
	}
	if err != nil {
		return store.User{}, "", err
	}
	user, err := s.store.AuthenticateMember(r.Context(), event, s.now())
	return user, signedHash, err
}

// admin additionally requires that the user is an admin right now.
func (s *server) admin(next memberHandler) http.HandlerFunc {
	return s.member("admin_unavailable", smallBody, func(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
		if user.Role != "admin" {
			s.writeError(w, http.StatusForbidden, "admin_required")
			return
		}
		next(w, r, user, body)
	})
}

func (s *server) authenticateMember(r *http.Request, limit int64) (store.User, []byte, error) {
	body, err := readBody(r, limit)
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

func readBody(r *http.Request, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err == nil && int64(len(body)) > limit {
		err = errBodyTooLarge
	}
	return body, err
}

// verifySignature checks everything about a signed request that needs no database.
func (s *server) verifySignature(r *http.Request, body []byte) (nip98.Event, error) {
	event, err := s.parseSigned(r)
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
	return event, event.CheckRequest(s.now(), r.Method, s.config.PublicURL+r.RequestURI, hash)
}

// parseSigned verifies the signature itself. The caller still has to compare what was signed
// with the request: r.RequestURI keeps the exact spelling that the client signed.
func (s *server) parseSigned(r *http.Request) (nip98.Event, error) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return nip98.Event{}, nip98.InvalidHeader
	}
	if !strings.HasPrefix(r.RequestURI, "/") {
		return nip98.Event{}, nip98.URLMismatch
	}
	return nip98.Parse(headers[0])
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
