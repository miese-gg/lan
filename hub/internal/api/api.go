// Package api serves the hub's HTTP API as defined in spec/protocol.
package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/miese-gg/lan/hub/internal/config"
	"github.com/miese-gg/lan/hub/internal/store"
)

// protocolVersions lists the wire versions this hub supports.
var protocolVersions = []string{"1.0"}

type server struct {
	config  config.Config
	store   *store.Store
	version string
	log     *slog.Logger
	now     func() time.Time
}

// New returns the handler for all hub routes.
func New(cfg config.Config, store *store.Store, version string, log *slog.Logger) http.Handler {
	return newHandler(&server{config: cfg, store: store, version: version, log: log, now: time.Now})
}

func newHandler(s *server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", s.getMeta)
	mux.HandleFunc("GET /api/v1/auth/me", s.member("hub_unavailable", smallBody, s.getCurrentIdentity))
	// Ten attempts at once, then ten per minute from one address.
	mux.HandleFunc("POST /api/v1/auth/register", s.limited(newLimiter(10, 6*time.Second), s.registerUser))
	mux.HandleFunc("GET /api/v1/admin/users", s.admin(s.listUsers))
	mux.HandleFunc("GET /api/v1/admin/invites", s.admin(s.listInvites))
	mux.HandleFunc("POST /api/v1/admin/invites", s.admin(s.createInvite))
	mux.HandleFunc("POST /api/v1/admin/invites/{invite_id}/revoke", s.admin(s.revokeInvite))
	mux.HandleFunc("POST /api/v1/admin/client", s.admin(s.publishClient))
	mux.HandleFunc("GET /api/v1/games", s.member("game_unavailable", smallBody, s.listGames))
	mux.HandleFunc("POST /api/v1/games", s.member("game_unavailable", gameBody, s.createGame))
	mux.HandleFunc("GET /api/v1/games/{game_id}", s.member("game_unavailable", smallBody, s.getGame))
	mux.HandleFunc("PUT /api/v1/games/{game_id}", s.member("game_unavailable", gameBody, s.editGame))
	mux.HandleFunc("PUT /api/v1/games/{game_id}/picture", s.setPicture)
	mux.HandleFunc("DELETE /api/v1/games/{game_id}/picture", s.member("game_unavailable", smallBody, s.removePicture))
	mux.HandleFunc("POST /api/v1/games/{game_id}/screenshots", s.addScreenshot)
	mux.HandleFunc("DELETE /api/v1/games/{game_id}/screenshots/{sha256}", s.member("game_unavailable", smallBody, s.removeScreenshot))
	mux.HandleFunc("GET /api/v1/pictures/{sha256}", s.member("game_unavailable", smallBody, s.getPicture))
	mux.HandleFunc("POST /api/v1/games/{game_id}/yank", s.member("game_unavailable", smallBody, s.yankGame))
	mux.HandleFunc("DELETE /api/v1/games/{game_id}/yank", s.member("game_unavailable", smallBody, s.yankGame))
	mux.HandleFunc("PUT /api/v1/admin/games/{game_id}/version", s.member("game_unavailable", smallBody, s.chooseVersion))
	mux.HandleFunc("GET /api/v1/games/{game_id}/releases", s.member("game_unavailable", smallBody, s.listReleases))
	mux.HandleFunc("POST /api/v1/games/{game_id}/releases", s.memberFirst("release_unavailable", publicationBody, s.publishRelease))
	mux.HandleFunc("GET /api/v1/releases/{release_id}", s.member("release_unavailable", smallBody, s.getRelease))
	mux.HandleFunc("POST /api/v1/releases/{release_id}/yank", s.member("game_unavailable", smallBody, s.yankRelease))
	mux.HandleFunc("DELETE /api/v1/releases/{release_id}/yank", s.member("game_unavailable", smallBody, s.yankRelease))
	mux.HandleFunc("POST /api/v1/artifact-uploads", s.member("upload_unavailable", smallBody, s.createUpload))
	mux.HandleFunc("GET /api/v1/artifact-uploads/{upload_id}", s.member("upload_unavailable", smallBody, s.getUpload))
	mux.HandleFunc("PATCH /api/v1/artifact-uploads/{upload_id}", s.appendChunk)
	mux.HandleFunc("POST /api/v1/artifact-uploads/{upload_id}/complete", s.member("upload_unavailable", smallBody, s.completeUpload))
	mux.HandleFunc("GET /api/v1/artifacts/{sha256}", s.member("artifact_unavailable", smallBody, s.downloadArtifact))
	mux.HandleFunc("GET /{$}", s.startPage)
	mux.HandleFunc("GET /kiosk", s.kioskPage)
	mux.HandleFunc("GET /download/{system}", s.downloadClient)
	mux.HandleFunc("GET /install.sh", s.installScript)
	mux.HandleFunc("GET /assets/{file}", s.getAsset)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		s.writeError(w, http.StatusNotFound, "not_found")
	})
	return s.logRequests(mux)
}

type meta struct {
	HubVersion         string   `json:"hub_version"`
	ProtocolVersions   []string `json:"protocol_versions"`
	CanonicalPublicURL string   `json:"canonical_public_url"`
	ServerTime         string   `json:"server_time"`
	MumbleURL          string   `json:"mumble_url"`
	HubPubkey          string   `json:"hub_pubkey"`
}

func (s *server) getMeta(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ready(r.Context()); err != nil {
		s.log.Error("database is not ready", "error", err)
		s.writeError(w, http.StatusServiceUnavailable, "hub_unavailable")
		return
	}
	s.writeJSON(w, http.StatusOK, meta{
		HubVersion:         s.version,
		ProtocolVersions:   protocolVersions,
		CanonicalPublicURL: s.config.PublicURL,
		ServerTime:         s.now().UTC().Format(time.RFC3339Nano),
		MumbleURL:          s.config.MumbleURL,
		HubPubkey:          s.store.HubPubkey(),
	})
}

func (s *server) writeJSON(w http.ResponseWriter, status int, value any) {
	header := w.Header()
	header.Set("Content-Type", "application/json")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.log.Debug("response not delivered", "error", err)
	}
}

func (s *server) writeError(w http.ResponseWriter, status int, code string) {
	s.writeJSON(w, status, map[string]string{"error": code})
}

// logRequests records the path but never the query, headers, or body, which can hold secrets.
func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", recorder.status,
			"duration", time.Since(started).Round(time.Microsecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// ReadFrom lets the operating system send files directly, without copying them through the hub.
func (r *statusRecorder) ReadFrom(source io.Reader) (int64, error) {
	return io.Copy(r.ResponseWriter, source)
}

// Unwrap lets http.ResponseController reach the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
