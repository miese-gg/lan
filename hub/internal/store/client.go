package store

import (
	"context"
	"errors"

	"github.com/miese-gg/lan/hub/internal/manifest"
)

// ClientFile is the client for one system, as it was published.
type ClientFile struct {
	Version string
	Format  string
	SHA256  string
	Size    int64
}

// Client returns the files of the release that new players should get, by operating system. The
// result is empty if there is none.
func (s *Store) Client(ctx context.Context) (map[string]ClientFile, error) {
	files := map[string]ClientFile{}
	game, err := s.Game(ctx, ClientGameID)
	if errors.Is(err, ErrGameNotFound) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	offered := game.SelectedID
	for _, release := range game.Releases {
		if game.SelectedID == "" && release.YankedAt == nil {
			offered = release.ID // The last one is the newest.
		}
	}
	if offered == "" {
		return files, nil
	}
	release, err := s.Release(ctx, offered)
	if err != nil {
		return nil, err
	}
	verified, err := manifest.Parse([]byte(release.ManifestJSON))
	if err != nil {
		return nil, err
	}
	for _, a := range verified.Artifacts {
		if a.Arch == "x86_64" {
			files[a.OS] = ClientFile{release.Version, a.Format, a.SHA256, a.Size}
		}
	}
	return files, nil
}
