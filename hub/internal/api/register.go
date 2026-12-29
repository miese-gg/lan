package api

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/miese-gg/lan/hub/internal/nickname"
	"github.com/miese-gg/lan/hub/internal/nip49"
	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

var (
	inviteCodePattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)
	pubkeyPattern       = regexp.MustCompile(`^[0-9a-f]{64}$`)
	mumbleSecretPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

type registerRequest struct {
	inviteCode, pubkey, nickname, ncryptsec string
}

func parseRegisterRequest(body []byte) (registerRequest, bool) {
	object, err := strictjson.Object(body, []string{"invite_code", "pubkey", "nickname", "ncryptsec", "mumble_secret"}, nil)
	if err != nil {
		return registerRequest{}, false
	}
	// A value of another type becomes "", which no rule accepts.
	text := func(name string) string { value, _ := object[name].(string); return value }
	request := registerRequest{text("invite_code"), text("pubkey"), text("nickname"), text("ncryptsec")}
	return request, inviteCodePattern.MatchString(request.inviteCode) && pubkeyPattern.MatchString(request.pubkey) &&
		nickname.Valid(request.nickname) && nip49.Valid(request.ncryptsec) && mumbleSecretPattern.MatchString(text("mumble_secret"))
}

type accountWithVoice struct {
	identity
	VoiceStatus string `json:"voice_status"`
}

func (s *server) registerUser(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r, smallBody)
	if errors.Is(err, errBodyTooLarge) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if err != nil {
		return // The client is gone.
	}
	request, ok := parseRegisterRequest(body)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	event, err := s.verifySignature(r, body)
	if err == nil && event.PubKey != request.pubkey {
		err = errors.New("signed by another key")
	}
	if err != nil {
		s.log.Info("registration rejected", "reason", err)
		s.writeError(w, http.StatusUnauthorized, "registration_rejected")
		return
	}
	user, err := s.store.Register(r.Context(), event, store.Registration{
		UserID:     NewID("user"),
		InviteCode: request.inviteCode,
		Nickname:   request.nickname,
		Ncryptsec:  request.ncryptsec,
	}, s.now())
	switch {
	case errors.Is(err, store.ErrReplay), errors.Is(err, store.ErrInviteRejected):
		s.log.Info("registration rejected", "reason", err)
		s.writeError(w, http.StatusUnauthorized, "registration_rejected")
	case errors.Is(err, store.ErrAccountConflict):
		s.log.Info("registration rejected", "reason", err)
		s.writeError(w, http.StatusConflict, "registration_rejected")
	case err != nil:
		s.unavailable(w, r, "registration_unavailable", err)
	default:
		// There is no voice server connection yet, so the client must set its secret later.
		s.writeJSON(w, http.StatusCreated, accountWithVoice{identityOf(user), "pending"})
	}
}
