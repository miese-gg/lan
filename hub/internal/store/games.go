package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/miese-gg/lan/hub/internal/nickname"
)

// ClientGameID is the reserved entry for the desktop client itself. It has no owner.
const ClientGameID = "@miese-client"

var (
	ErrGameNotFound   = errors.New("game not found")
	ErrGameIDConflict = errors.New("game ID is already claimed")
)

type NewGame struct {
	ID            string
	Title         string
	DescriptionMD string
	Tags          []string
	Players       *Players // nil if unknown
}

// Players is how many people can play together.
type Players struct {
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

// columns returns the values for the database.
func (p *Players) columns() (least, most any) {
	if p == nil {
		return nil, nil
	}
	return p.Min, p.Max
}

func playersOf(least, most sql.NullInt64) *Players {
	if !least.Valid || !most.Valid {
		return nil
	}
	return &Players{least.Int64, most.Int64}
}

func samePlayers(a, b *Players) bool {
	return a == b || a != nil && b != nil && *a == *b
}

type Target struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
	Size int64  `json:"size"`
}

// ReleaseSummary holds times in Unix milliseconds.
type ReleaseSummary struct {
	ID          string
	Version     string
	Seq         int64
	PublishedAt int64
	Targets     []Target
	YankedAt    *int64
	YankReason  string
}

type Game struct {
	NewGame
	Picture    *Picture  // without its content
	Shots      []Picture // like Picture, in the order in which they were added
	Owner      User      // Empty for the client. PubKey is empty if the owner has no active key.
	CreatedAt  int64
	YankedAt   *int64
	YankReason string
	SelectedID string
	Required   bool
	Releases   []ReleaseSummary // in ascending order
}

type GameQuery struct {
	Text  string
	Tag   string
	After string
	Limit int
}

// CreateGame claims an ID. Repeating the same request by the owner returns the existing game.
func (s *Store) CreateGame(ctx context.Context, owner string, game NewGame, now time.Time) (result Game, created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Game{}, false, err
	}
	defer tx.Rollback()
	tags, encoded, err := sortTags(game.Tags)
	if err != nil {
		return Game{}, false, err
	}
	least, most := game.Players.columns()
	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO games (id, title, description_md, tags_json, players_min, players_max, owner_user_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		game.ID, game.Title, game.DescriptionMD, encoded, least, most, owner, now.UnixMilli())
	if err != nil {
		return Game{}, false, err
	}
	added, err := inserted.RowsAffected()
	if err != nil {
		return Game{}, false, err
	}
	if added == 1 {
		if err := audit(ctx, tx, now, ByUser(owner), "game_create", details{"game_id": game.ID}); err != nil {
			return Game{}, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Game{}, false, err
	}
	result, err = s.Game(ctx, game.ID)
	if err != nil {
		return Game{}, false, err
	}
	same := result.Owner.ID == owner && result.YankedAt == nil && result.Title == game.Title &&
		result.DescriptionMD == game.DescriptionMD && slices.Equal(result.Tags, tags) &&
		samePlayers(result.Players, game.Players)
	if added == 0 && !same {
		return Game{}, false, ErrGameIDConflict
	}
	return result, added == 1, nil
}

// sortTags returns the tags in their stored order, and as they are written to the database.
func sortTags(given []string) (tags []string, encoded string, err error) {
	tags = slices.Sorted(slices.Values(given))
	if tags == nil {
		tags = []string{}
	}
	data, err := json.Marshal(tags)
	return tags, string(data), err
}

// Game returns one game with all its releases, also if it was withdrawn.
func (s *Store) Game(ctx context.Context, id string) (Game, error) {
	game := Game{NewGame: NewGame{ID: id}}
	var tags string
	var picture Picture
	var least, most sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT title, description_md, tags_json, players_min, players_max, games.created_at, yanked_at, coalesce(yank_reason, ''),
			coalesce(selected_release_id, ''), required,
			coalesce(users.id, ''), coalesce(users.nickname, ''), coalesce(users.role, ''), coalesce(user_keys.pubkey, ''),
			coalesce(pictures.sha256, ''), coalesce(pictures.mime, ''), coalesce(length(pictures.content), 0)
		FROM games LEFT JOIN users ON users.id = owner_user_id
		LEFT JOIN pictures ON pictures.sha256 = picture_sha256
		LEFT JOIN user_keys ON user_keys.user_id = users.id AND user_keys.revoked_at IS NULL
		WHERE games.id = ?`, id,
	).Scan(&game.Title, &game.DescriptionMD, &tags, &least, &most, &game.CreatedAt, &game.YankedAt, &game.YankReason,
		&game.SelectedID, &game.Required, &game.Owner.ID, &game.Owner.Nickname, &game.Owner.Role, &game.Owner.PubKey,
		&picture.SHA256, &picture.MIME, &picture.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return Game{}, ErrGameNotFound
	}
	if err != nil {
		return Game{}, err
	}
	if err := json.Unmarshal([]byte(tags), &game.Tags); err != nil {
		return Game{}, err
	}
	game.Players = playersOf(least, most)
	if picture.SHA256 != "" {
		game.Picture = &picture
	}
	if game.Shots, err = s.shots(ctx, id); err != nil {
		return Game{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, version, version_seq, published_at, targets_json, yanked_at, coalesce(yank_reason, '')
		FROM releases WHERE game_id = ? ORDER BY version_seq`, id)
	if err != nil {
		return Game{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var release ReleaseSummary
		var targets string
		if err := rows.Scan(&release.ID, &release.Version, &release.Seq, &release.PublishedAt, &targets, &release.YankedAt, &release.YankReason); err != nil {
			return Game{}, err
		}
		if err := json.Unmarshal([]byte(targets), &release.Targets); err != nil {
			return Game{}, err
		}
		game.Releases = append(game.Releases, release)
	}
	return game, rows.Err()
}

func (s *Store) shots(ctx context.Context, id string) ([]Picture, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sha256, mime, length(content) FROM screenshots JOIN pictures USING (sha256)
		WHERE game_id = ? ORDER BY number`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shots []Picture
	for rows.Next() {
		var shot Picture
		if err := rows.Scan(&shot.SHA256, &shot.MIME, &shot.Size); err != nil {
			return nil, err
		}
		shots = append(shots, shot)
	}
	return shots, rows.Err()
}

// Notes is what is new in one release.
type Notes struct {
	ID          string
	Version     string
	Seq         int64
	PublishedAt int64
	ChangelogMD string
}

// History returns what is new in the releases below before, from the newest to the oldest and
// without withdrawn ones, and whether there are more.
func (s *Store) History(ctx context.Context, id string, before int64, limit int) (history []Notes, more bool, err error) {
	var exists bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM games WHERE id = ?)", id).Scan(&exists); err != nil {
		return nil, false, err
	}
	if !exists {
		return nil, false, ErrGameNotFound
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, version, version_seq, published_at, manifest_json ->> 'changelog_md' FROM releases
		WHERE game_id = ? AND version_seq < ? AND yanked_at IS NULL ORDER BY version_seq DESC LIMIT ?`, id, before, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var notes Notes
		if err := rows.Scan(&notes.ID, &notes.Version, &notes.Seq, &notes.PublishedAt, &notes.ChangelogMD); err != nil {
			return nil, false, err
		}
		history = append(history, notes)
	}
	if len(history) > limit {
		history, more = history[:limit], true
	}
	return history, more, rows.Err()
}

// Games returns one page of the catalogue by ID, and the ID to continue after or "".
func (s *Store) Games(ctx context.Context, query GameQuery) ([]Game, string, error) {
	matches, err := s.matchingGames(ctx, query)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(matches) > query.Limit {
		matches = matches[:query.Limit]
		next = matches[query.Limit-1]
	}
	games := []Game{}
	for _, id := range matches {
		game, err := s.Game(ctx, id)
		if err != nil {
			return nil, "", err
		}
		games = append(games, game)
	}
	return games, next, nil
}

// matchingGames returns up to one ID more than the page holds. SQLite cannot compare without
// regard to case beyond ASCII, so the text filter runs here.
func (s *Store) matchingGames(ctx context.Context, query GameQuery) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, title, tags_json FROM games WHERE yanked_at IS NULL AND id <> ? AND id > ? ORDER BY id", ClientGameID, query.After)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	text := nickname.Key(query.Text)
	matches := []string{}
	for rows.Next() && len(matches) <= query.Limit {
		var id, title, encoded string
		if err := rows.Scan(&id, &title, &encoded); err != nil {
			return nil, err
		}
		var tags []string
		if err := json.Unmarshal([]byte(encoded), &tags); err != nil {
			return nil, err
		}
		if query.Tag != "" && !slices.Contains(tags, query.Tag) {
			continue
		}
		if strings.Contains(nickname.Key(title), text) || strings.Contains(id, text) {
			matches = append(matches, id)
		}
	}
	return matches, rows.Err()
}
