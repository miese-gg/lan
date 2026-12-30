package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/miese-gg/lan/hub/internal/builtin"
	"github.com/miese-gg/lan/hub/internal/manifest"
	"github.com/miese-gg/lan/hub/internal/semver"
)

var (
	ErrClientVersion = errors.New("the version is not higher than all earlier ones")
	ErrClientInvalid = errors.New("an archive is not a usable client")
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

// PublishBuiltIn publishes the client in folder if its version is higher than all versions that
// this hub has signed before, and then returns that version. Otherwise it returns "".
func (s *Store) PublishBuiltIn(ctx context.Context, folder, releaseID string, now time.Time) (string, error) {
	version, err := builtin.Version(folder)
	if err != nil || version == "" {
		return "", err
	}
	if !semver.Valid(version) {
		return "", fmt.Errorf("%q is not a version like 0.1.0", version)
	}
	// Checked before the archives are read, because this is what happens at almost every start.
	if err := s.checkClientVersion(ctx, s.db, version); errors.Is(err, ErrClientVersion) {
		return "", nil
	} else if err != nil {
		return "", err
	}

	files := []clientArchive{}
	defer func() {
		for _, file := range files {
			os.Remove(file.temporary)
		}
	}()
	artifacts := []map[string]any{}
	for _, archive := range builtin.Archives {
		file := clientArchive{temporary: s.uploadPath("client-" + archive.Name())}
		err := copyFile(filepath.Join(folder, archive.Name()), file.temporary)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		files = append(files, file)
		if err != nil {
			return "", err
		}
		described, err := describe(&files[len(files)-1], archive, version)
		if err != nil {
			return "", fmt.Errorf("%s: %w", archive.Name(), err)
		}
		artifacts = append(artifacts, described...)
	}
	if len(files) == 0 {
		return "", errors.New("there is no archive")
	}
	if err := s.saveClient(ctx, Host, version, releaseID, files, artifacts, now); err != nil {
		return "", err
	}
	return version, nil
}

// PublishUploaded signs and publishes archives that an admin has uploaded. hashes has their
// SHA-256 by operating system.
func (s *Store) PublishUploaded(ctx context.Context, user User, version string, hashes map[string]string, releaseID string, now time.Time) (Game, error) {
	if user.Role != "admin" {
		return Game{}, ErrAdminRequired
	}
	if err := s.checkClientVersion(ctx, s.db, version); err != nil {
		return Game{}, err
	}
	files, artifacts := []clientArchive{}, []map[string]any{}
	for _, archive := range builtin.Archives {
		hash, given := hashes[archive.OS]
		if !given {
			continue
		}
		if _, err := s.Artifact(ctx, hash); errors.Is(err, ErrArtifactNotFound) {
			return Game{}, ErrArtifactsMissing
		} else if err != nil {
			return Game{}, err
		}
		file := clientArchive{temporary: s.artifactPath(hash)}
		described, err := describe(&file, archive, version)
		if err != nil {
			return Game{}, fmt.Errorf("%w: %s: %w", ErrClientInvalid, archive.Name(), err)
		}
		files, artifacts = append(files, file), append(artifacts, described...)
	}
	if err := s.saveClient(ctx, ByUser(user.ID), version, releaseID, files, artifacts, now); err != nil {
		return Game{}, err
	}
	return s.Game(ctx, ClientGameID)
}

// checkClientVersion accepts only a version that is higher than all this hub has signed before.
func (s *Store) checkClientVersion(ctx context.Context, db rowsQuerier, version string) error {
	rows, err := db.QueryContext(ctx, "SELECT version FROM releases WHERE game_id = ? AND signer_pubkey = ?", ClientGameID, s.HubPubkey())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var other string
		if err := rows.Scan(&other); err != nil {
			return err
		}
		if semver.Compare(version, other) <= 0 {
			return ErrClientVersion
		}
	}
	return rows.Err()
}

type rowsQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type clientArchive struct {
	// temporary is where the archive is before it is published, or its final place if it was uploaded.
	temporary string
	Declaration
	pieces []string
}

// describe fills in file and returns its manifest entries, one for each kind of processor.
func describe(file *clientArchive, archive builtin.Archive, version string) ([]map[string]any, error) {
	info, err := os.Stat(file.temporary)
	if err != nil {
		return nil, err
	}
	hash, pieces, err := hashFile(file.temporary, info.Size())
	if err != nil {
		return nil, err
	}
	contents, program, err := archive.Files(file.temporary)
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("miesegg-%s-%s.%s", version, archive.OS, archive.Format)
	file.Declaration, file.pieces = Declaration{SHA256: hash, Size: info.Size(), Filename: name, MIME: archive.MIME}, pieces
	result := []map[string]any{}
	for _, arch := range archive.Archs {
		result = append(result, map[string]any{
			"os": archive.OS, "arch": arch, "filename": name, "format": archive.Format,
			"size": info.Size(), "sha256": hash, "piece_sha256": pieces, "files": contents,
			"launch": map[string]any{"path": program, "args": []string{}, "working_dir": "."},
		})
	}
	return result, nil
}

// saveClient signs the release and saves it together with its files.
func (s *Store) saveClient(ctx context.Context, actor Actor, version, releaseID string, files []clientArchive, artifacts []map[string]any, now time.Time) (err error) {
	// Cleanup must not delete a file between its move and the commit.
	s.files.Lock()
	defer s.files.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.checkClientVersion(ctx, tx, version); err != nil {
		return err
	}
	var seq int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(version_seq), 0) + 1 FROM releases WHERE game_id = ?", ClientGameID).Scan(&seq); err != nil {
		return err
	}
	signed, text, signature, err := manifest.Sign(map[string]any{
		"manifest_version": 1, "game_id": ClientGameID, "version": version, "version_seq": seq,
		"created_at": now.UTC().Format("2006-01-02T15:04:05Z"), "signer_pubkey": s.HubPubkey(), "changelog_md": "", "artifacts": artifacts,
	}, s.hubKey)
	if err != nil {
		return err
	}
	moved := []string{}
	defer func() {
		if err != nil {
			for _, path := range moved {
				os.Remove(path)
			}
		}
	}()
	for _, file := range files {
		pieces, err := json.Marshal(file.pieces)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO artifacts (sha256, size, filename, mime, piece_sha256_json, created_at, unused_since)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			file.SHA256, file.Size, file.Filename, file.MIME, string(pieces), now.UnixMilli(), now.UnixMilli())
		if err != nil {
			return err
		}
		added, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if added == 0 {
			continue // The hub already has this file.
		}
		if err := moveFile(file.temporary, s.artifactPath(file.SHA256)); err != nil {
			return err
		}
		moved = append(moved, s.artifactPath(file.SHA256))
	}
	if _, err := insertRelease(ctx, tx, actor, Publication{releaseID, signed, text, signature}, now); err != nil {
		return err
	}
	return tx.Commit()
}

func copyFile(source, target string) error {
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	return errors.Join(err, to.Sync(), to.Close())
}
