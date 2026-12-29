package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/miese-gg/lan/hub/internal/manifest"
)

var (
	ErrReleaseNotFound   = errors.New("release not found")
	ErrGameMismatch      = errors.New("release belongs to another game")
	ErrNotOwner          = errors.New("user does not own the game")
	ErrAdminRequired     = errors.New("user is not an admin")
	ErrWithdrawn         = errors.New("game or release is withdrawn")
	ErrSequenceConflict  = errors.New("not the next sequence number")
	ErrVersionConflict   = errors.New("version name already exists")
	ErrArtifactsMissing  = errors.New("a file was not uploaded")
	ErrArtifactsMismatch = errors.New("a file has another size or other pieces")
)

// Publication is a manifest whose content and signature have already been verified.
type Publication struct {
	ReleaseID string
	Manifest  manifest.Manifest
	JSON      string
	Signature string
}

type Release struct {
	ReleaseSummary
	GameID       string
	SignerPubkey string
	ManifestJSON string
	Signature    string
}

// Publish adds a release. Publishing the same manifest again returns the existing release. For
// sequence and version conflicts, nextSeq is the sequence number that would be accepted.
func (s *Store) Publish(ctx context.Context, user User, gameID string, p Publication, now time.Time) (release Release, created bool, nextSeq int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Release{}, false, 0, err
	}
	defer tx.Rollback()
	fail := func(err error) (Release, bool, int64, error) { return Release{}, false, nextSeq, err }

	// The key may have been replaced since the request was signed.
	var active bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM user_keys WHERE pubkey = ? AND user_id = ? AND revoked_at IS NULL)",
		p.Manifest.SignerPubkey, user.ID).Scan(&active); err != nil {
		return fail(err)
	}
	if !active {
		return fail(ErrKeyNotActive)
	}
	var owner string
	var withdrawn bool
	err = tx.QueryRowContext(ctx, "SELECT coalesce(owner_user_id, ''), yanked_at IS NOT NULL FROM games WHERE id = ?", gameID).Scan(&owner, &withdrawn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fail(ErrGameNotFound)
	case err != nil:
		return fail(err)
	case p.Manifest.GameID != gameID:
		return fail(ErrGameMismatch)
	case owner != user.ID: // Nobody owns the client, so only the hub publishes it.
		return fail(ErrNotOwner)
	case withdrawn:
		return fail(ErrWithdrawn)
	}

	var existing string
	err = tx.QueryRowContext(ctx, "SELECT id FROM releases WHERE game_id = ? AND version_seq = ? AND manifest_json = ?",
		gameID, p.Manifest.Seq, p.JSON).Scan(&existing)
	if err == nil {
		release, err = releaseFrom(ctx, tx, existing)
		return release, false, 0, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fail(err)
	}
	var taken bool
	if err := tx.QueryRowContext(ctx,
		"SELECT coalesce(max(version_seq), 0) + 1, coalesce(max(version = ?), 0) FROM releases WHERE game_id = ?",
		p.Manifest.Version, gameID).Scan(&nextSeq, &taken); err != nil {
		return fail(err)
	}
	if p.Manifest.Seq != nextSeq {
		return fail(ErrSequenceConflict)
	}
	if taken {
		return fail(ErrVersionConflict)
	}
	if release, err = insertRelease(ctx, tx, Desktop(user.ID), p, now); err != nil {
		return fail(err)
	}
	return release, true, 0, tx.Commit()
}

// insertRelease saves a release whose right to be published and number have been checked.
func insertRelease(ctx context.Context, tx *sql.Tx, actor Actor, p Publication, now time.Time) (Release, error) {
	targets := []Target{}
	for _, a := range p.Manifest.Artifacts {
		stored, err := artifactFrom(ctx, tx, a.SHA256)
		if errors.Is(err, ErrArtifactNotFound) {
			return Release{}, ErrArtifactsMissing
		}
		if err != nil {
			return Release{}, err
		}
		if stored.Size != a.Size || !slices.Equal(stored.Pieces, a.Pieces) {
			return Release{}, ErrArtifactsMismatch
		}
		targets = append(targets, Target{a.OS, a.Arch, a.Size})
	}
	encoded, err := json.Marshal(targets)
	if err != nil {
		return Release{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO releases (id, game_id, version, version_seq, signer_pubkey, manifest_json, manifest_sig, targets_json, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ReleaseID, p.Manifest.GameID, p.Manifest.Version, p.Manifest.Seq, p.Manifest.SignerPubkey, p.JSON, p.Signature, string(encoded), now.UnixMilli()); err != nil {
		return Release{}, err
	}
	for _, a := range p.Manifest.Artifacts {
		// Several systems may share one file.
		if _, err := tx.ExecContext(ctx, "INSERT INTO release_artifacts (release_id, sha256) VALUES (?, ?) ON CONFLICT DO NOTHING", p.ReleaseID, a.SHA256); err != nil {
			return Release{}, err
		}
	}
	if err := audit(ctx, tx, now, actor, "release_publish",
		details{"game_id": p.Manifest.GameID, "release_id": p.ReleaseID, "version": p.Manifest.Version}); err != nil {
		return Release{}, err
	}
	return releaseFrom(ctx, tx, p.ReleaseID)
}

func releaseFrom(ctx context.Context, db querier, id string) (Release, error) {
	r := Release{ReleaseSummary: ReleaseSummary{ID: id}}
	err := db.QueryRowContext(ctx, `
		SELECT game_id, version, version_seq, signer_pubkey, manifest_json, manifest_sig, published_at, yanked_at, coalesce(yank_reason, '')
		FROM releases WHERE id = ?`, id,
	).Scan(&r.GameID, &r.Version, &r.Seq, &r.SignerPubkey, &r.ManifestJSON, &r.Signature, &r.PublishedAt, &r.YankedAt, &r.YankReason)
	if errors.Is(err, sql.ErrNoRows) {
		return Release{}, ErrReleaseNotFound
	}
	return r, err
}

// Release returns a release exactly as it was published, also if it was withdrawn since.
func (s *Store) Release(ctx context.Context, id string) (Release, error) {
	return releaseFrom(ctx, s.db, id)
}

// change is one step of a game change: a statement and its arguments.
type change struct {
	query string
	args  []any
}

// controlGame runs one administrative change of a game. decide returns nothing if the game is
// already as requested; then no audit entry is written either.
func (s *Store) controlGame(ctx context.Context, user User, action string, now time.Time,
	decide func(tx *sql.Tx) (gameID string, changes []change, fields details, err error)) (Game, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Game{}, err
	}
	defer tx.Rollback()
	gameID, changes, fields, err := decide(tx)
	if err != nil {
		return Game{}, err
	}
	for _, step := range changes {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return Game{}, err
		}
	}
	if len(changes) > 0 {
		if err := audit(ctx, tx, now, Desktop(user.ID), action, fields); err != nil {
			return Game{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Game{}, err
	}
	return s.Game(ctx, gameID)
}

// YankRelease withdraws a release. A selected release also loses that role.
func (s *Store) YankRelease(ctx context.Context, user User, id, reason string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "release_yank", now, func(tx *sql.Tx) (string, []change, details, error) {
		gameID, owner, withdrawn, err := releaseState(ctx, tx, id)
		switch {
		case err != nil:
			return "", nil, nil, err
		case user.Role != "admin" && user.ID != owner:
			return "", nil, nil, ErrNotOwner
		case withdrawn:
			return gameID, nil, nil, nil
		}
		return gameID, []change{
			{"UPDATE releases SET yanked_at = ?, yank_reason = ? WHERE id = ?", []any{now.UnixMilli(), reason, id}},
			{"UPDATE games SET selected_release_id = NULL, required = 0 WHERE selected_release_id = ?", []any{id}},
		}, details{"game_id": gameID, "release_id": id, "reason": reason}, nil
	})
}

// UnyankRelease makes a withdrawn release available again.
func (s *Store) UnyankRelease(ctx context.Context, user User, id string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "release_unyank", now, func(tx *sql.Tx) (string, []change, details, error) {
		gameID, _, withdrawn, err := releaseState(ctx, tx, id)
		switch {
		case err != nil:
			return "", nil, nil, err
		case user.Role != "admin":
			return "", nil, nil, ErrAdminRequired
		case !withdrawn:
			return gameID, nil, nil, nil
		}
		return gameID, []change{{"UPDATE releases SET yanked_at = NULL, yank_reason = NULL WHERE id = ?", []any{id}}},
			details{"game_id": gameID, "release_id": id}, nil
	})
}

func releaseState(ctx context.Context, tx *sql.Tx, id string) (gameID, owner string, withdrawn bool, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT games.id, coalesce(games.owner_user_id, ''), releases.yanked_at IS NOT NULL
		FROM releases JOIN games ON games.id = releases.game_id WHERE releases.id = ?`, id).Scan(&gameID, &owner, &withdrawn)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrReleaseNotFound
	}
	return gameID, owner, withdrawn, err
}

// YankGame withdraws a whole game.
func (s *Store) YankGame(ctx context.Context, user User, id, reason string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "game_yank", now, func(tx *sql.Tx) (string, []change, details, error) {
		withdrawn, _, _, err := gameState(ctx, tx, user, id)
		if err != nil || withdrawn {
			return id, nil, nil, err
		}
		return id, []change{{"UPDATE games SET yanked_at = ?, yank_reason = ? WHERE id = ?", []any{now.UnixMilli(), reason, id}}},
			details{"game_id": id, "reason": reason}, nil
	})
}

// UnyankGame makes a withdrawn game available again.
func (s *Store) UnyankGame(ctx context.Context, user User, id string, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "game_unyank", now, func(tx *sql.Tx) (string, []change, details, error) {
		withdrawn, _, _, err := gameState(ctx, tx, user, id)
		if err != nil || !withdrawn {
			return id, nil, nil, err
		}
		return id, []change{{"UPDATE games SET yanked_at = NULL, yank_reason = NULL WHERE id = ?", []any{id}}}, details{"game_id": id}, nil
	})
}

// ChooseVersion recommends or requires a release, or returns to the newest with an empty ID.
func (s *Store) ChooseVersion(ctx context.Context, user User, gameID, releaseID string, required bool, now time.Time) (Game, error) {
	return s.controlGame(ctx, user, "version_choose", now, func(tx *sql.Tx) (string, []change, details, error) {
		withdrawn, selected, isRequired, err := gameState(ctx, tx, user, gameID)
		if err != nil {
			return "", nil, nil, err
		}
		rule := "newest"
		if releaseID != "" {
			releaseGame, _, releaseWithdrawn, err := releaseState(ctx, tx, releaseID)
			switch {
			case err != nil:
				return "", nil, nil, err
			case releaseGame != gameID:
				return "", nil, nil, ErrGameMismatch
			case withdrawn || releaseWithdrawn:
				return "", nil, nil, ErrWithdrawn
			}
			rule = "recommended"
			if required {
				rule = "required"
			}
		}
		if selected == releaseID && isRequired == required {
			return gameID, nil, nil, nil
		}
		return gameID, []change{{"UPDATE games SET selected_release_id = ?, required = ? WHERE id = ?", []any{nullable(releaseID), required, gameID}}},
			details{"game_id": gameID, "version_rule": rule, "release_id": nullable(releaseID)}, nil
	})
}

func gameState(ctx context.Context, tx *sql.Tx, user User, id string) (withdrawn bool, selected string, required bool, err error) {
	if user.Role != "admin" {
		return false, "", false, ErrAdminRequired
	}
	err = tx.QueryRowContext(ctx, "SELECT yanked_at IS NOT NULL, coalesce(selected_release_id, ''), required FROM games WHERE id = ?", id).
		Scan(&withdrawn, &selected, &required)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrGameNotFound
	}
	return withdrawn, selected, required, err
}
