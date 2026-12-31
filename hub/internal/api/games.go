package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/miese-gg/lan/hub/internal/store"
	"github.com/miese-gg/lan/hub/internal/strictjson"
)

// slugPattern is used for game IDs and tags, which differ only in length.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type gameOwner struct {
	UserID       string  `json:"user_id"`
	Nickname     string  `json:"nickname"`
	ActivePubkey *string `json:"active_pubkey"`
}

type releaseSummary struct {
	ReleaseID   string         `json:"release_id"`
	Version     string         `json:"version"`
	VersionSeq  int64          `json:"version_seq"`
	PublishedAt string         `json:"published_at"`
	Targets     []store.Target `json:"targets"`
}

type yankedRelease struct {
	ReleaseID  string `json:"release_id"`
	Version    string `json:"version"`
	VersionSeq int64  `json:"version_seq"`
	YankedAt   string `json:"yanked_at"`
	YankReason string `json:"yank_reason"`
}

type gamePicture struct {
	SHA256 string `json:"sha256"`
	MIME   string `json:"mime"`
	Size   int64  `json:"size"`
}

type game struct {
	GameID          string          `json:"game_id"`
	Title           string          `json:"title"`
	DescriptionMD   string          `json:"description_md"`
	Tags            []string        `json:"tags"`
	Players         *store.Players  `json:"players"`
	Owner           *gameOwner      `json:"owner"`
	CreatedAt       string          `json:"created_at"`
	YankedAt        *string         `json:"yanked_at"`
	YankReason      *string         `json:"yank_reason"`
	VersionRule     string          `json:"version_rule"`
	Picture         *gamePicture    `json:"picture"`
	Screenshots     []gamePicture   `json:"screenshots"`
	SelectedRelease *releaseSummary `json:"selected_release"`
	YankedReleases  []yankedRelease `json:"yanked_releases"`
	NextVersionSeq  int64           `json:"next_version_seq"`
	LatestRelease   *releaseSummary `json:"latest_release"`
}

type gameList struct {
	Games     []game  `json:"games"`
	NextAfter *string `json:"next_after"`
}

func gameOf(g store.Game) game {
	result := game{
		GameID: g.ID, Title: g.Title, DescriptionMD: g.DescriptionMD, Tags: g.Tags, Players: g.Players,
		CreatedAt: timestamp(g.CreatedAt), YankedAt: timestampOrNull(g.YankedAt), YankReason: orNull(g.YankReason),
		VersionRule: "newest", Screenshots: []gamePicture{}, YankedReleases: []yankedRelease{}, NextVersionSeq: 1,
	}
	if g.Owner.ID != "" {
		result.Owner = &gameOwner{g.Owner.ID, g.Owner.Nickname, orNull(g.Owner.PubKey)}
	}
	if g.Picture != nil {
		result.Picture = &gamePicture{g.Picture.SHA256, g.Picture.MIME, g.Picture.Size}
	}
	for _, shot := range g.Shots {
		result.Screenshots = append(result.Screenshots, gamePicture{shot.SHA256, shot.MIME, shot.Size})
	}
	for _, r := range g.Releases {
		result.NextVersionSeq = r.Seq + 1
		if r.YankedAt != nil {
			result.YankedReleases = append(result.YankedReleases, yankedRelease{r.ID, r.Version, r.Seq, timestamp(*r.YankedAt), r.YankReason})
			continue
		}
		summary := &releaseSummary{r.ID, r.Version, r.Seq, timestamp(r.PublishedAt), r.Targets}
		result.LatestRelease = summary
		if r.ID == g.SelectedID {
			result.SelectedRelease = summary
			result.VersionRule = "recommended"
			if g.Required {
				result.VersionRule = "required"
			}
		}
	}
	return result
}

func validSlug(text string, maxLength int) bool {
	return len(text) <= maxLength && slugPattern.MatchString(text)
}

func validTitle(title string) bool {
	length := utf8.RuneCountInString(title)
	if length < 1 || length > 80 {
		return false
	}
	for _, character := range title {
		if character < 0x20 || character == 0x7f {
			return false
		}
	}
	first, _ := utf8.DecodeRuneInString(title)
	last, _ := utf8.DecodeLastRuneInString(title)
	return !unicode.IsSpace(first) && !unicode.IsSpace(last)
}

func parseNewGame(body []byte) (store.NewGame, bool) {
	object, err := strictjson.Object(body, []string{"game_id", "title", "description_md", "tags"}, []string{"players"})
	if err != nil {
		return store.NewGame{}, false
	}
	result, ok := parseGameTexts(object)
	result.ID, _ = object["game_id"].(string)
	return result, ok && validSlug(result.ID, 64)
}

func parsePlayers(value any) (*store.Players, bool) {
	object, _ := value.(map[string]any)
	number := func(name string) (int64, bool) {
		given, _ := object[name].(json.Number)
		result, err := given.Int64()
		return result, err == nil && result >= 1 && result <= 999
	}
	least, leastOK := number("min")
	most, mostOK := number("max")
	return &store.Players{Min: least, Max: most}, len(object) == 2 && leastOK && mostOK && least <= most
}

// parseGameTexts reads the fields that can be edited later.
func parseGameTexts(object map[string]any) (store.NewGame, bool) {
	var result store.NewGame
	var descriptionOK bool
	result.Title, _ = object["title"].(string)
	result.DescriptionMD, descriptionOK = object["description_md"].(string)
	tags, tagsOK := object["tags"].([]any)
	seen := map[string]bool{}
	for _, item := range tags {
		tag, _ := item.(string)
		if !validSlug(tag, 32) || seen[tag] {
			return store.NewGame{}, false
		}
		seen[tag] = true
		result.Tags = append(result.Tags, tag)
	}
	playersOK := true
	if given, exists := object["players"]; exists {
		result.Players, playersOK = parsePlayers(given)
	}
	return result, playersOK && tagsOK && len(tags) <= 10 && validTitle(result.Title) &&
		descriptionOK && utf8.RuneCountInString(result.DescriptionMD) <= 65536
}

func (s *server) createGame(w http.ResponseWriter, r *http.Request, user store.User, body []byte) {
	request, ok := parseNewGame(body)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, created, err := s.store.CreateGame(r.Context(), user.ID, request, s.now())
	switch {
	case errors.Is(err, store.ErrGameIDConflict):
		s.writeError(w, http.StatusConflict, "game_id_conflict")
	case err != nil:
		s.unavailable(w, r, "game_unavailable", err)
	case created:
		s.writeJSON(w, http.StatusCreated, gameOf(result))
	default:
		s.writeJSON(w, http.StatusOK, gameOf(result))
	}
}

func (s *server) getGame(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	id := r.PathValue("game_id")
	if !validGameID(id) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, err := s.store.Game(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrGameNotFound):
		s.writeError(w, http.StatusNotFound, "game_not_found")
	case err != nil:
		s.unavailable(w, r, "game_unavailable", err)
	default:
		s.writeJSON(w, http.StatusOK, gameOf(result))
	}
}

type releaseNotes struct {
	ReleaseID   string `json:"release_id"`
	Version     string `json:"version"`
	VersionSeq  int64  `json:"version_seq"`
	PublishedAt string `json:"published_at"`
	ChangelogMD string `json:"changelog_md"`
}

type releaseHistory struct {
	Releases   []releaseNotes `json:"releases"`
	NextBefore *int64         `json:"next_before"`
}

func parseHistoryQuery(raw string) (before int64, limit int, ok bool) {
	before, limit = math.MaxInt64, 20
	values, err := url.ParseQuery(raw)
	if err != nil {
		return 0, 0, false
	}
	for name, given := range values {
		switch {
		case len(given) != 1:
			return 0, 0, false
		case name == "before":
			before, err = strconv.ParseInt(given[0], 10, 64)
			ok = err == nil && before >= 1 && before <= 1<<53-1
		case name == "limit":
			limit, err = strconv.Atoi(given[0])
			ok = err == nil && limit >= 1 && limit <= 50
		default:
			ok = true // Later versions may add parameters.
		}
		if !ok {
			return 0, 0, false
		}
	}
	return before, limit, true
}

func (s *server) listReleases(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	id := r.PathValue("game_id")
	before, limit, ok := parseHistoryQuery(r.URL.RawQuery)
	if !ok || !validGameID(id) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	history, more, err := s.store.History(r.Context(), id, before, limit)
	switch {
	case errors.Is(err, store.ErrGameNotFound):
		s.writeError(w, http.StatusNotFound, "game_not_found")
		return
	case err != nil:
		s.unavailable(w, r, "game_unavailable", err)
		return
	}
	answer := releaseHistory{Releases: []releaseNotes{}}
	for _, notes := range history {
		answer.Releases = append(answer.Releases, releaseNotes{notes.ID, notes.Version, notes.Seq, timestamp(notes.PublishedAt), notes.ChangelogMD})
	}
	if more {
		answer.NextBefore = &history[len(history)-1].Seq
	}
	s.writeJSON(w, http.StatusOK, answer)
}

func parseGameQuery(raw string) (query store.GameQuery, ok bool) {
	query.Limit = 50
	values, err := url.ParseQuery(raw)
	if err != nil {
		return query, false
	}
	for name, given := range values {
		if len(given) != 1 {
			return query, false
		}
		value := given[0]
		switch name {
		case "q":
			query.Text = value
			ok = value != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= 64
		case "tag":
			query.Tag = value
			ok = validSlug(value, 32)
		case "after":
			query.After = value
			ok = validSlug(value, 64)
		case "limit":
			query.Limit, err = strconv.Atoi(value)
			ok = err == nil && query.Limit >= 1 && query.Limit <= 100
		default:
			ok = true // Later versions may add parameters.
		}
		if !ok {
			return query, false
		}
	}
	return query, true
}

func (s *server) listGames(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	query, ok := parseGameQuery(r.URL.RawQuery)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	games, next, err := s.store.Games(r.Context(), query)
	if err != nil {
		s.unavailable(w, r, "game_unavailable", err)
		return
	}
	list := gameList{Games: []game{}, NextAfter: orNull(next)}
	for _, item := range games {
		list.Games = append(list.Games, gameOf(item))
	}
	s.writeJSON(w, http.StatusOK, list)
}
