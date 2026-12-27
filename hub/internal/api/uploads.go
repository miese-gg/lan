package api

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/miesegg/hub/internal/nip98"
	"github.com/miesegg/hub/internal/store"
	"github.com/miesegg/hub/internal/strictjson"
)

// chunkTimeout is ample for one chunk even on a slow connection, and keeps a stuck client from
// blocking its upload forever.
const chunkTimeout = 5 * time.Minute

// MIME types become a response header later, so only visible ASCII is allowed.
var mimePattern = regexp.MustCompile(`^[!-.0-~]+/[!-.0-~]+$`)

type uploadStatus struct {
	UploadID       string `json:"upload_id"`
	Status         string `json:"status"`
	Offset         int64  `json:"offset"`
	ExpectedSize   int64  `json:"expected_size"`
	ExpectedSHA256 string `json:"expected_sha256"`
	ExpiresAt      string `json:"expires_at"`
}

type uploadStatusError struct {
	Error        string `json:"error"`
	UploadID     string `json:"upload_id"`
	Offset       int64  `json:"offset"`
	ExpectedSize int64  `json:"expected_size"`
}

type completedArtifact struct {
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Filename string `json:"filename"`
	MIME     string `json:"mime"`
	Status   string `json:"status"`
}

func uploadStatusOf(u store.Upload) uploadStatus {
	return uploadStatus{u.ID, u.Status, u.Offset, u.Size, u.SHA256, timestamp(u.ExpiresAt)}
}

func parseDeclaration(body []byte) (store.Declaration, bool) {
	object, err := strictjson.Object(body, []string{"expected_sha256", "expected_size", "filename", "mime"}, nil)
	if err != nil {
		return store.Declaration{}, false
	}
	hash, _ := object["expected_sha256"].(string)
	filename, _ := object["filename"].(string)
	mime, _ := object["mime"].(string)
	size, sizeOK := strictjson.Integer(object["expected_size"])
	return store.Declaration{SHA256: hash, Size: size, Filename: filename, MIME: mime},
		sizeOK && size >= 1 && pubkeyPattern.MatchString(hash) && validFilename(filename) && len(mime) <= 128 && mimePattern.MatchString(mime)
}

func validFilename(name string) bool {
	length := utf8.RuneCountInString(name)
	return length >= 1 && length <= 255 && !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == '/' || r == '\\' })
}

func (s *server) createUpload(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	declared, ok := parseDeclaration(body)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	upload, created, err := s.store.CreateUpload(r.Context(), user.ID, NewID("upload"), declared, s.now())
	if err != nil {
		s.uploadFailed(w, r, upload, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	s.writeJSON(w, status, uploadStatusOf(upload))
}

func (s *server) getUpload(w http.ResponseWriter, r *http.Request, user store.User, _ []byte) {
	upload, err := s.store.Upload(r.Context(), user.ID, r.PathValue("upload_id"), s.now())
	if err != nil {
		s.uploadFailed(w, r, upload, err)
		return
	}
	s.writeJSON(w, http.StatusOK, uploadStatusOf(upload))
}

func (s *server) completeUpload(w http.ResponseWriter, r *http.Request, user store.User, _ []byte) {
	artifact, upload, err := s.store.CompleteUpload(r.Context(), user.ID, r.PathValue("upload_id"), s.now())
	if err != nil {
		s.uploadFailed(w, r, upload, err)
		return
	}
	s.writeJSON(w, http.StatusOK, completedArtifact{artifact.SHA256, artifact.Size, artifact.Filename, artifact.MIME, "complete"})
}

// appendChunk signs in before it reads the body, so that strangers cannot make the hub store
// anything. The signed hash is compared while the chunk is written to disk.
func (s *server) appendChunk(w http.ResponseWriter, r *http.Request) {
	event, err := s.parseSigned(r)
	var signedHash string
	if err == nil {
		signedHash, err = event.CheckTarget(s.now(), r.Method, s.config.PublicURL+r.RequestURI)
	}
	if err == nil && signedHash == "" {
		err = nip98.MissingPayload
	}
	var user store.User
	if err == nil {
		user, err = s.store.AuthenticateMember(r.Context(), event, s.now())
	}
	if err != nil {
		s.signInFailed(w, r, "upload_unavailable", err)
		return
	}
	offset, ok := parseOffset(r.Header.Values("Upload-Offset"))
	// Clients always know the length of a chunk, and the hub needs it to refuse early.
	if !ok || r.ContentLength < 0 {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	// Test servers do not support deadlines; real connections do.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(chunkTimeout))
	upload, err := s.store.AppendChunk(r.Context(), user.ID, r.PathValue("upload_id"), offset, r.ContentLength, r.Body, signedHash, s.now())
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	if err != nil {
		s.uploadFailed(w, r, upload, err)
		return
	}
	s.writeJSON(w, http.StatusOK, uploadStatusOf(upload))
}

func parseOffset(values []string) (int64, bool) {
	if len(values) != 1 || values[0] == "" || strings.Trim(values[0], "0123456789") != "" {
		return 0, false
	}
	offset, err := strconv.ParseInt(values[0], 10, 64)
	return offset, err == nil && offset <= strictjson.MaxInteger
}

func (s *server) uploadFailed(w http.ResponseWriter, r *http.Request, upload store.Upload, err error) {
	withStatus := func(status int, code string) {
		s.writeJSON(w, status, uploadStatusError{code, upload.ID, upload.Offset, upload.Size})
	}
	switch {
	case errors.Is(err, store.ErrUploadNotFound):
		s.writeError(w, http.StatusNotFound, "upload_not_found")
	case errors.Is(err, store.ErrUploadExpired):
		s.writeError(w, http.StatusGone, "upload_expired")
	case errors.Is(err, store.ErrUploadClosed):
		withStatus(http.StatusConflict, "upload_rejected")
	case errors.Is(err, store.ErrOffsetMismatch):
		withStatus(http.StatusConflict, "upload_offset_mismatch")
	case errors.Is(err, store.ErrUploadIncomplete):
		withStatus(http.StatusConflict, "upload_incomplete")
	case errors.Is(err, store.ErrUploadHashMismatch):
		s.writeError(w, http.StatusUnprocessableEntity, "upload_hash_mismatch")
	case errors.Is(err, store.ErrDeclarationConflict):
		s.writeError(w, http.StatusConflict, "upload_declaration_conflict")
	case errors.Is(err, store.ErrTooManyUploads):
		w.Header().Set("Retry-After", "60")
		s.writeError(w, http.StatusTooManyRequests, "rate_limited")
	case errors.Is(err, store.ErrChunkTooLarge):
		s.writeError(w, http.StatusRequestEntityTooLarge, "upload_chunk_too_large")
	case errors.Is(err, store.ErrChunkHashMismatch):
		s.log.Info("sign-in rejected", "path", r.URL.Path, "reason", nip98.PayloadMismatch)
		s.writeError(w, http.StatusUnauthorized, "authentication_required")
	case errors.Is(err, store.ErrEmptyChunk), errors.Is(err, store.ErrChunkOverflow), errors.Is(err, store.ErrChunkIncomplete):
		s.writeError(w, http.StatusBadRequest, "invalid_request")
	default:
		s.unavailable(w, r, "upload_unavailable", err)
	}
}
