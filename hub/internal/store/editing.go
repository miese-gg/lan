package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	ErrEditRejected    = errors.New("user is neither the owner nor an admin")
	ErrPictureNotFound = errors.New("picture not found")
)

// Picture is an image whose content has already been checked.
type Picture struct {
	SHA256  string
	MIME    string
	Size    int64
	Content []byte
}

type editableGame struct{ title, description, tags, picture string }

// editable returns the current values if the user may change them.
func editable(ctx context.Context, tx *sql.Tx, user User, id string) (editableGame, error) {
	var game editableGame
	var owner string
	err := tx.QueryRowContext(ctx, "SELECT title, description_md, tags_json, coalesce(picture_sha256, ''), coalesce(owner_user_id, '') FROM games WHERE id = ?", id).
		Scan(&game.title, &game.description, &game.tags, &game.picture, &owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return game, ErrGameNotFound
	case err != nil:
		return game, err
	case user.Role != "admin" && user.ID != owner:
		return game, ErrEditRejected
	}
	return game, nil
}

// EditGame replaces title, description, and tags of the game with the given ID.
func (s *Store) EditGame(ctx context.Context, user User, game NewGame, now time.Time) (Game, error) {
	_, tags, err := sortTags(game.Tags)
	if err != nil {
		return Game{}, err
	}
	return s.controlGame(ctx, user, "game_edit", now, func(tx *sql.Tx) (string, []change, details, error) {
		current, err := editable(ctx, tx, user, game.ID)
		if err != nil || current.title == game.Title && current.description == game.DescriptionMD && current.tags == tags {
			return game.ID, nil, nil, err
		}
		return game.ID, []change{{"UPDATE games SET title = ?, description_md = ?, tags_json = ? WHERE id = ?",
			[]any{game.Title, game.DescriptionMD, tags, game.ID}}}, details{"game_id": game.ID}, nil
	})
}

// deleteUnusedPicture removes a picture unless another game still shows it.
func deleteUnusedPicture(hash string) change {
	return change{"DELETE FROM pictures WHERE sha256 = ? AND NOT EXISTS (SELECT 1 FROM games WHERE picture_sha256 = pictures.sha256)", []any{hash}}
}

// SetPicture sets or replaces a game's picture.
func (s *Store) SetPicture(ctx context.Context, user User, id string, picture Picture, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "picture_set", now, func(tx *sql.Tx) (string, []change, details, error) {
		current, err := editable(ctx, tx, user, id)
		if err != nil || current.picture == picture.SHA256 {
			return id, nil, nil, err
		}
		return id, []change{
			{"INSERT INTO pictures (sha256, mime, content) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", []any{picture.SHA256, picture.MIME, picture.Content}},
			{"UPDATE games SET picture_sha256 = ? WHERE id = ?", []any{picture.SHA256, id}},
			deleteUnusedPicture(current.picture),
		}, details{"game_id": id, "sha256": picture.SHA256}, nil
	})
}

// RemovePicture leaves a game without a picture.
func (s *Store) RemovePicture(ctx context.Context, user User, id string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "picture_remove", now, func(tx *sql.Tx) (string, []change, details, error) {
		current, err := editable(ctx, tx, user, id)
		if err != nil || current.picture == "" {
			return id, nil, nil, err
		}
		return id, []change{
			{"UPDATE games SET picture_sha256 = NULL WHERE id = ?", []any{id}},
			deleteUnusedPicture(current.picture),
		}, details{"game_id": id}, nil
	})
}

// Picture returns a picture with its content.
func (s *Store) Picture(ctx context.Context, hash string) (Picture, error) {
	picture := Picture{SHA256: hash}
	err := s.db.QueryRowContext(ctx, "SELECT mime, content FROM pictures WHERE sha256 = ?", hash).Scan(&picture.MIME, &picture.Content)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrPictureNotFound
	}
	picture.Size = int64(len(picture.Content))
	return picture, err
}
