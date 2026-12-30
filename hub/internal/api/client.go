package api

import (
	"net/http"

	"github.com/miese-gg/lan/hub/internal/builtin"
	"github.com/miese-gg/lan/hub/internal/semver"
	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

// parseClientRequest returns the version and the archives' hashes by operating system.
func parseClientRequest(body []byte) (version string, hashes map[string]string, ok bool) {
	object, err := strictjson.Object(body, []string{"version", "archives"}, nil)
	if err != nil {
		return "", nil, false
	}
	version, _ = object["version"].(string)
	archives, _ := object["archives"].(map[string]any)
	hashes = map[string]string{}
	for _, archive := range builtin.Archives {
		if value, given := archives[archive.OS]; given {
			hash, _ := value.(string)
			if !pubkeyPattern.MatchString(hash) {
				return "", nil, false
			}
			hashes[archive.OS] = hash
		}
	}
	return version, hashes, len(hashes) > 0 && len(hashes) == len(archives) && semver.Valid(version)
}

func (s *server) publishClient(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	version, hashes, ok := parseClientRequest(body)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		game, err := s.store.PublishUploaded(r.Context(), user, version, hashes, NewID("release"), s.now())
		if err != nil {
			s.log.Info("the uploaded client was not published", "version", version, "reason", err)
		} else {
			s.log.Info("published an uploaded client", "version", version, "admin", user.Nickname)
		}
		return game, err
	})
}
