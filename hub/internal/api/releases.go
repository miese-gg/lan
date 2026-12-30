package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miese-gg/lan/hub/internal/manifest"
	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

// maxManifest is the longest manifest text in characters.
const maxManifest = 16 << 20

type release struct {
	ReleaseID    string  `json:"release_id"`
	GameID       string  `json:"game_id"`
	Version      string  `json:"version"`
	VersionSeq   int64   `json:"version_seq"`
	SignerPubkey string  `json:"signer_pubkey"`
	PublishedAt  string  `json:"published_at"`
	ManifestJSON string  `json:"manifest_json"`
	ManifestSig  string  `json:"manifest_sig"`
	YankedAt     *string `json:"yanked_at"`
	YankReason   *string `json:"yank_reason"`
}

func releaseOf(r store.Release) release {
	return release{r.ID, r.GameID, r.Version, r.Seq, r.SignerPubkey, timestamp(r.PublishedAt), r.ManifestJSON, r.Signature,
		timestampOrNull(r.YankedAt), orNull(r.YankReason)}
}

func validGameID(id string) bool { return id == store.ClientGameID || validSlug(id, 64) }

func parsePublication(body []byte) (text, signature string, ok bool) {
	object, err := strictjson.Object(body, []string{"manifest_json", "manifest_sig"}, nil)
	if err != nil {
		return "", "", false
	}
	text, _ = object["manifest_json"].(string)
	signature, _ = object["manifest_sig"].(string)
	length := utf8.RuneCountInString(text)
	return text, signature, length >= 2 && length <= maxManifest && len(signature) == 128 && strings.Trim(signature, "0123456789abcdef") == ""
}

func (s *server) publishRelease(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	gameID := r.PathValue("game_id")
	text, signature, ok := parsePublication(body)
	if !ok || !validGameID(gameID) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	verified, err := manifest.Parse([]byte(text))
	if err == nil {
		// Verify against the manifest's own signer first, so that a broken signature and a
		// correct one by someone else get different answers.
		verified, err = manifest.Verify(text, signature, verified.SignerPubkey)
	}
	if err != nil {
		s.log.Info("release rejected", "game", gameID, "reason", err)
		code := "release_manifest_invalid"
		switch {
		case errors.Is(err, manifest.Noncanonical):
			code = "release_noncanonical_manifest"
		case errors.Is(err, manifest.SignatureMismatch):
			code = "release_signature_invalid"
		}
		s.writeError(w, http.StatusUnprocessableEntity, code)
		return
	}
	if verified.SignerPubkey != user.PubKey {
		s.writeError(w, http.StatusForbidden, "release_ownership_rejected")
		return
	}
	published, created, next, err := s.store.Publish(r.Context(), user, gameID,
		store.Publication{ReleaseID: NewID("release"), Manifest: verified, JSON: text, Signature: signature}, s.now())
	if errors.Is(err, store.ErrSequenceConflict) || errors.Is(err, store.ErrVersionConflict) {
		code := "release_sequence_conflict"
		if errors.Is(err, store.ErrVersionConflict) {
			code = "release_version_conflict"
		}
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": code, "expected_version_seq": next})
		return
	}
	if err != nil {
		s.releaseFailed(w, r, "release_unavailable", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.writeJSON(w, status, releaseOf(published))
}

func (s *server) getRelease(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	id := r.PathValue("release_id")
	if !objectIDPattern.MatchString(id) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	found, err := s.store.Release(r.Context(), id)
	if err != nil {
		s.releaseFailed(w, r, "release_unavailable", err)
		return
	}
	s.writeJSON(w, http.StatusOK, releaseOf(found))
}

func (s *server) releaseFailed(w http.ResponseWriter, r *http.Request, unavailable string, err error) {
	for _, known := range []struct {
		err    error
		status int
		code   string
	}{
		{store.ErrKeyNotActive, http.StatusUnauthorized, "authentication_required"},
		{store.ErrNotOwner, http.StatusForbidden, "release_ownership_rejected"},
		{store.ErrEditRejected, http.StatusForbidden, "game_ownership_rejected"},
		{store.ErrAdminRequired, http.StatusForbidden, "admin_required"},
		{store.ErrGameNotFound, http.StatusNotFound, "game_not_found"},
		{store.ErrReleaseNotFound, http.StatusNotFound, "release_not_found"},
		{store.ErrGameMismatch, http.StatusConflict, "release_game_mismatch"},
		{store.ErrScreenshotsFull, http.StatusConflict, "screenshots_full"},
		{store.ErrWithdrawn, http.StatusConflict, "release_state_rejected"},
		{store.ErrClientVersion, http.StatusConflict, "client_version_rejected"},
		{store.ErrClientInvalid, http.StatusUnprocessableEntity, "client_invalid"},
		{store.ErrArtifactsMissing, http.StatusUnprocessableEntity, "release_artifacts_missing"},
		{store.ErrArtifactsMismatch, http.StatusUnprocessableEntity, "release_artifacts_mismatch"},
	} {
		if errors.Is(err, known.err) {
			s.writeError(w, known.status, known.code)
			return
		}
	}
	s.unavailable(w, r, unavailable, err)
}

func parseYank(body []byte) (reason string, ok bool) {
	object, err := strictjson.Object(body, []string{"reason"}, nil)
	if err != nil {
		return "", false
	}
	reason, _ = object["reason"].(string)
	return reason, utf8.RuneCountInString(reason) <= 500 && strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsSpace(r) })
}

func parseVersionChoice(body []byte) (releaseID string, required, ok bool) {
	object, err := strictjson.Object(body, []string{"release_id", "required"}, nil)
	if err != nil {
		return "", false, false
	}
	required, ok = object["required"].(bool)
	if object["release_id"] == nil {
		return "", required, ok && !required
	}
	releaseID, _ = object["release_id"].(string)
	return releaseID, required, ok && objectIDPattern.MatchString(releaseID)
}

// changeGame answers with the game as it is after the change.
func (s *server) changeGame(w http.ResponseWriter, r *http.Request, change func() (store.Game, error)) {
	changed, err := change()
	if err != nil {
		s.releaseFailed(w, r, "game_unavailable", err)
		return
	}
	s.writeJSON(w, http.StatusOK, gameOf(changed))
}

func (s *server) yankRelease(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	id := r.PathValue("release_id")
	reason, ok := "", true
	if r.Method == http.MethodPost {
		reason, ok = parseYank(body)
	}
	if !ok || !objectIDPattern.MatchString(id) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		if r.Method == http.MethodDelete {
			return s.store.UnyankRelease(r.Context(), user, id, s.now())
		}
		return s.store.YankRelease(r.Context(), user, id, reason, s.now())
	})
}

func (s *server) yankGame(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	id := r.PathValue("game_id")
	reason, ok := "", true
	if r.Method == http.MethodPost {
		reason, ok = parseYank(body)
	}
	if !ok || !validSlug(id, 64) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		if r.Method == http.MethodDelete {
			return s.store.UnyankGame(r.Context(), user, id, s.now())
		}
		return s.store.YankGame(r.Context(), user, id, reason, s.now())
	})
}

func (s *server) chooseVersion(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	id := r.PathValue("game_id")
	releaseID, required, ok := parseVersionChoice(body)
	if !ok || !validSlug(id, 64) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		return s.store.ChooseVersion(r.Context(), user, id, releaseID, required, s.now())
	})
}
