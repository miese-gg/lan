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
	ErrScreenshotsFull = errors.New("the game already has the most screenshots allowed")
)

const maxScreenshots = 6

// Picture is an image whose content has already been checked.
type Picture struct {
	SHA256  string
	MIME    string
	Size    int64
	Content []byte
}

type editableGame struct {
	title, description, tags, picture string
	players                           *Players
}

// editable returns the current values if the user may change them.
func editable(ctx context.Context, tx *sql.Tx, user User, id string) (editableGame, error) {
	var game editableGame
	var owner string
	var least, most sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT title, description_md, tags_json, coalesce(picture_sha256, ''), coalesce(owner_user_id, ''), players_min, players_max FROM games WHERE id = ?", id).
		Scan(&game.title, &game.description, &game.tags, &game.picture, &owner, &least, &most)
	game.players = playersOf(least, most)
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

// EditGame replaces title, description, and tags of the game with the given ID, and the players if
// they are given.
func (s *Store) EditGame(ctx context.Context, user User, game NewGame, now time.Time) (Game, error) {
	_, tags, err := sortTags(game.Tags)
	if err != nil {
		return Game{}, err
	}
	return s.controlGame(ctx, user, "game_edit", now, func(tx *sql.Tx) (string, []change, details, error) {
		current, err := editable(ctx, tx, user, game.ID)
		players := game.Players
		if players == nil {
			players = current.players
		}
		if err != nil || current.title == game.Title && current.description == game.DescriptionMD && current.tags == tags && samePlayers(current.players, players) {
			return game.ID, nil, nil, err
		}
		least, most := players.columns()
		return game.ID, []change{{"UPDATE games SET title = ?, description_md = ?, tags_json = ?, players_min = ?, players_max = ? WHERE id = ?",
			[]any{game.Title, game.DescriptionMD, tags, least, most, game.ID}}}, details{"game_id": game.ID}, nil
	})
}

// deleteUnusedPicture removes a picture unless something still shows it.
func deleteUnusedPicture(hash string) change {
	return change{`DELETE FROM pictures WHERE sha256 = ?
		AND NOT EXISTS (SELECT 1 FROM games WHERE picture_sha256 = pictures.sha256)
		AND NOT EXISTS (SELECT 1 FROM screenshots WHERE screenshots.sha256 = pictures.sha256)`, []any{hash}}
}

func insertPicture(picture Picture) change {
	return change{"INSERT INTO pictures (sha256, mime, content) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", []any{picture.SHA256, picture.MIME, picture.Content}}
}

// SetPicture sets or replaces a game's picture.
func (s *Store) SetPicture(ctx context.Context, user User, id string, picture Picture, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "picture_set", now, func(tx *sql.Tx) (string, []change, details, error) {
		current, err := editable(ctx, tx, user, id)
		if err != nil || current.picture == picture.SHA256 {
			return id, nil, nil, err
		}
		return id, []change{
			insertPicture(picture),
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

// screenshots tells how many screenshots a game has, and whether this is one of them.
func screenshots(ctx context.Context, tx *sql.Tx, id, hash string) (count int, known bool, err error) {
	err = tx.QueryRowContext(ctx, "SELECT count(*), coalesce(max(sha256 = ?), 0) FROM screenshots WHERE game_id = ?", hash, id).Scan(&count, &known)
	return count, known, err
}

// AddScreenshot adds a picture after the game's other screenshots.
func (s *Store) AddScreenshot(ctx context.Context, user User, id string, picture Picture, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "screenshot_add", now, func(tx *sql.Tx) (string, []change, details, error) {
		if _, err := editable(ctx, tx, user, id); err != nil {
			return id, nil, nil, err
		}
		count, known, err := screenshots(ctx, tx, id, picture.SHA256)
		if err != nil || known {
			return id, nil, nil, err
		}
		if count >= maxScreenshots {
			return id, nil, nil, ErrScreenshotsFull
		}
		return id, []change{
			insertPicture(picture),
			{"INSERT INTO screenshots (game_id, sha256) VALUES (?, ?)", []any{id, picture.SHA256}},
		}, details{"game_id": id, "sha256": picture.SHA256}, nil
	})
}

// RemoveScreenshot removes one screenshot of a game, if it has it.
func (s *Store) RemoveScreenshot(ctx context.Context, user User, id, hash string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "screenshot_remove", now, func(tx *sql.Tx) (string, []change, details, error) {
		if _, err := editable(ctx, tx, user, id); err != nil {
			return id, nil, nil, err
		}
		if _, known, err := screenshots(ctx, tx, id, hash); err != nil || !known {
			return id, nil, nil, err
		}
		return id, []change{
			{"DELETE FROM screenshots WHERE game_id = ? AND sha256 = ?", []any{id, hash}},
			deleteUnusedPicture(hash),
		}, details{"game_id": id, "sha256": hash}, nil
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
