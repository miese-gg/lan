package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/miese-gg/lan/hub/internal/nip98"
	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

const (
	maxPicture       = 2 << 20
	maxPictureWidth  = 1920
	maxPictureHeight = 1080
)

func parseEdit(body []byte) (store.NewGame, bool) {
	object, err := strictjson.Object(body, []string{"title", "description_md", "tags"}, []string{"players"})
	if err != nil {
		return store.NewGame{}, false
	}
	return parseGameTexts(object)
}

func (s *server) editGame(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	edited, ok := parseEdit(body)
	edited.ID = r.PathValue("game_id")
	if !ok || !validSlug(edited.ID, 64) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		return s.store.EditGame(r.Context(), user, edited, s.now())
	})
}

// validPicture decodes the whole image. The size is checked first, so that a small file cannot
// claim a huge image and fill the memory.
func validPicture(mime string, content []byte) bool {
	var decodeConfig func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch mime {
	case "image/jpeg":
		decodeConfig, decode = jpeg.DecodeConfig, jpeg.Decode
	case "image/png":
		decodeConfig, decode = png.DecodeConfig, png.Decode
	default:
		return false
	}
	config, err := decodeConfig(bytes.NewReader(content))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > maxPictureWidth || config.Height > maxPictureHeight {
		return false
	}
	_, err = decode(bytes.NewReader(content))
	return err == nil
}

type pictureChange func(ctx context.Context, user store.User, id string, picture store.Picture, now time.Time) (store.Game, error)

func (s *server) setPicture(w http.ResponseWriter, r *http.Request) {
	s.receivePicture(w, r, s.store.SetPicture)
}

func (s *server) addScreenshot(w http.ResponseWriter, r *http.Request) {
	s.receivePicture(w, r, s.store.AddScreenshot)
}

// receivePicture signs in before it reads the picture, like memberFirst, but has its own answer
// for one that is too large.
func (s *server) receivePicture(w http.ResponseWriter, r *http.Request, save pictureChange) {
	user, signedHash, err := s.authenticateTarget(r)
	var content []byte
	if err == nil {
		content, err = readBody(r, maxPicture)
	}
	if errors.Is(err, errBodyTooLarge) {
		s.writeError(w, http.StatusRequestEntityTooLarge, "picture_too_large")
		return
	}
	sum := sha256.Sum256(content)
	hash := hex.EncodeToString(sum[:])
	if err == nil && hash != signedHash {
		err = nip98.PayloadMismatch
	}
	if err != nil {
		s.signInFailed(w, r, "game_unavailable", err)
		return
	}
	id, mime := r.PathValue("game_id"), r.Header.Get("Content-Type")
	if !validSlug(id, 64) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if !validPicture(mime, content) {
		s.writeError(w, http.StatusUnprocessableEntity, "picture_invalid")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		return save(r.Context(), user, id, store.Picture{SHA256: hash, MIME: mime, Content: content}, s.now())
	})
}

func (s *server) removePicture(w http.ResponseWriter, r *http.Request, user store.User, _ []byte) {
	id := r.PathValue("game_id")
	if !validSlug(id, 64) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		return s.store.RemovePicture(r.Context(), user, id, s.now())
	})
}

func (s *server) removeScreenshot(w http.ResponseWriter, r *http.Request, user store.User, _ []byte) {
	id, hash := r.PathValue("game_id"), r.PathValue("sha256")
	if !validSlug(id, 64) || !pubkeyPattern.MatchString(hash) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.changeGame(w, r, func() (store.Game, error) {
		return s.store.RemoveScreenshot(r.Context(), user, id, hash, s.now())
	})
}

func (s *server) getPicture(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	hash := r.PathValue("sha256")
	if !pubkeyPattern.MatchString(hash) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	picture, err := s.store.Picture(r.Context(), hash)
	switch {
	case errors.Is(err, store.ErrPictureNotFound):
		s.writeError(w, http.StatusNotFound, "picture_not_found")
		return
	case err != nil:
		s.unavailable(w, r, "game_unavailable", err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", picture.MIME)
	header.Set("Content-Length", strconv.FormatInt(picture.Size, 10))
	header.Set("Cache-Control", "private, immutable")
	header.Set("X-Content-Type-Options", "nosniff")
	if _, err := w.Write(picture.Content); err != nil {
		s.log.Debug("picture not delivered", "error", err)
	}
}
