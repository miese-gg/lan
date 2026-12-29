package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrUploadNotFound      = errors.New("upload not found")
	ErrUploadExpired       = errors.New("upload expired")
	ErrUploadClosed        = errors.New("upload is complete or failed")
	ErrUploadIncomplete    = errors.New("upload is incomplete")
	ErrUploadHashMismatch  = errors.New("uploaded bytes have another hash")
	ErrDeclarationConflict = errors.New("declaration conflicts with an active upload")
	ErrTooManyUploads      = errors.New("too many active uploads")
	ErrNoSpace             = errors.New("not enough free disk space")
	ErrEmptyChunk          = errors.New("chunk is empty")
	ErrChunkTooLarge       = errors.New("chunk is too large")
	ErrChunkOverflow       = errors.New("chunk exceeds the declared size")
	ErrChunkIncomplete     = errors.New("chunk was not received completely")
	ErrChunkHashMismatch   = errors.New("chunk has another hash than signed")
	ErrOffsetMismatch      = errors.New("chunk does not start at the current offset")
	ErrArtifactNotFound    = errors.New("artifact not found")
)

const (
	// PieceSize is the unit in which clients check downloads.
	PieceSize = 4 << 20
	// MaxChunk is the largest accepted upload chunk.
	MaxChunk = 16 << 20

	uploadLifetime  = 24 * time.Hour
	unusedLifetime  = 7 * 24 * time.Hour
	maxActive       = 10
	reservedSpace   = 1 << 30
	statusReceiving = "receiving"
	statusAwaiting  = "awaiting_completion"
	statusComplete  = "complete"
)

type Declaration struct {
	SHA256   string
	Size     int64
	Filename string
	MIME     string
}

type Upload struct {
	Declaration
	ID        string
	Offset    int64
	Status    string
	ExpiresAt int64 // Unix milliseconds
}

type Artifact struct {
	Declaration
	Pieces []string
}

func (s *Store) uploadPath(id string) string     { return filepath.Join(s.dir, "uploads", id) }
func (s *Store) artifactPath(hash string) string { return filepath.Join(s.dir, "artifacts", hash) }

const uploadColumns = "SELECT id, expected_sha256, expected_size, filename, mime, offset, status, expires_at FROM uploads"

func scanUpload(row interface{ Scan(...any) error }) (Upload, error) {
	var u Upload
	err := row.Scan(&u.ID, &u.SHA256, &u.Size, &u.Filename, &u.MIME, &u.Offset, &u.Status, &u.ExpiresAt)
	return u, err
}

// CreateUpload starts an upload, or returns the owner's active one for the same content. If the
// hub already has the content, the result is complete and nothing needs to be sent.
func (s *Store) CreateUpload(ctx context.Context, owner, newID string, declared Declaration, now time.Time) (upload Upload, created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Upload{}, false, err
	}
	defer tx.Rollback()

	var size int64
	err = tx.QueryRowContext(ctx, "SELECT size FROM artifacts WHERE sha256 = ?", declared.SHA256).Scan(&size)
	if err == nil {
		if size != declared.Size {
			return Upload{}, false, ErrDeclarationConflict
		}
		if err := renewArtifact(ctx, tx, declared.SHA256, now); err != nil {
			return Upload{}, false, err
		}
		upload, err = scanUpload(tx.QueryRowContext(ctx,
			uploadColumns+" WHERE expected_sha256 = ? AND owner_user_id = ? AND status = 'complete' LIMIT 1", declared.SHA256, owner))
		if errors.Is(err, sql.ErrNoRows) {
			upload, err = Upload{declared, newID, size, statusComplete, now.Add(uploadLifetime).UnixMilli()}, nil
		}
		if err != nil {
			return Upload{}, false, err
		}
		return upload, false, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Upload{}, false, err
	}

	const active = " WHERE owner_user_id = ? AND status IN ('receiving', 'awaiting_completion') AND expires_at > ?"
	existing, err := scanUpload(tx.QueryRowContext(ctx, uploadColumns+active+" AND expected_sha256 = ? LIMIT 1", owner, now.UnixMilli(), declared.SHA256))
	if err == nil {
		if existing.Declaration != declared {
			return existing, false, ErrDeclarationConflict
		}
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Upload{}, false, err
	}

	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM uploads"+active, owner, now.UnixMilli()).Scan(&count); err != nil {
		return Upload{}, false, err
	}
	if count >= maxActive {
		return Upload{}, false, ErrTooManyUploads
	}
	// Space that other active uploads still need counts as used.
	var promised int64
	if err := tx.QueryRowContext(ctx,
		"SELECT coalesce(sum(expected_size - offset), 0) FROM uploads WHERE status = 'receiving' AND expires_at > ?", now.UnixMilli(),
	).Scan(&promised); err != nil {
		return Upload{}, false, err
	}
	free, err := s.freeSpace(s.dir)
	if err != nil {
		return Upload{}, false, err
	}
	if declared.Size > free-promised-reservedSpace {
		return Upload{}, false, ErrNoSpace
	}
	upload = Upload{declared, newID, 0, statusReceiving, now.Add(uploadLifetime).UnixMilli()}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO uploads (id, owner_user_id, expected_sha256, expected_size, filename, mime, offset, status, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		upload.ID, owner, upload.SHA256, upload.Size, upload.Filename, upload.MIME, upload.Status, upload.ExpiresAt); err != nil {
		return Upload{}, false, err
	}
	return upload, true, tx.Commit()
}

// Upload returns the owner's upload. An expired one is closed and its bytes are deleted.
func (s *Store) Upload(ctx context.Context, owner, id string, now time.Time) (Upload, error) {
	unlock, err := s.uploads.lock(ctx, id)
	if err != nil {
		return Upload{}, err
	}
	defer unlock()
	return s.ownedUpload(ctx, owner, id, now)
}

// ownedUpload requires that the caller holds the upload's lock.
func (s *Store) ownedUpload(ctx context.Context, owner, id string, now time.Time) (Upload, error) {
	upload, err := scanUpload(s.db.QueryRowContext(ctx, uploadColumns+" WHERE id = ? AND owner_user_id = ?", id, owner))
	if errors.Is(err, sql.ErrNoRows) {
		return Upload{}, ErrUploadNotFound
	}
	if err != nil {
		return Upload{}, err
	}
	active := upload.Status == statusReceiving || upload.Status == statusAwaiting
	if upload.Status == "expired" || active && now.UnixMilli() >= upload.ExpiresAt {
		return Upload{}, errors.Join(ErrUploadExpired, s.closeUpload(ctx, id, "expired"))
	}
	return upload, nil
}

// closeUpload ends an upload without a result and deletes its bytes.
func (s *Store) closeUpload(ctx context.Context, id, status string) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE uploads SET status = ? WHERE id = ?", status, id); err != nil {
		return err
	}
	return removeIfExists(s.uploadPath(id))
}

// AppendChunk adds length bytes at offset. The bytes count only once they are safely on disk
// and match the signed hash; until then a repeated chunk simply overwrites them.
func (s *Store) AppendChunk(ctx context.Context, owner, id string, offset, length int64, body io.Reader, signedHash string, now time.Time) (Upload, error) {
	unlock, err := s.uploads.lock(ctx, id)
	if err != nil {
		return Upload{}, err
	}
	defer unlock()
	upload, err := s.ownedUpload(ctx, owner, id, now)
	if err != nil {
		return Upload{}, err
	}
	switch {
	case upload.Status == statusComplete || upload.Status == "failed":
		return upload, ErrUploadClosed
	case length <= 0:
		return upload, ErrEmptyChunk
	case length > s.maxChunk:
		return upload, ErrChunkTooLarge
	case offset != upload.Offset:
		return upload, ErrOffsetMismatch
	case length > upload.Size-offset:
		return upload, ErrChunkOverflow
	}

	if err := s.writeChunk(id, offset, length, body, signedHash); err != nil {
		return upload, err
	}
	// The bytes have arrived, so finish even if the client is gone.
	ctx = context.WithoutCancel(ctx)
	upload.Offset += length
	upload.ExpiresAt = now.Add(uploadLifetime).UnixMilli()
	if upload.Offset == upload.Size {
		upload.Status = statusAwaiting
	}
	_, err = s.db.ExecContext(ctx, "UPDATE uploads SET offset = ?, status = ?, expires_at = ? WHERE id = ?",
		upload.Offset, upload.Status, upload.ExpiresAt, id)
	return upload, err
}

func (s *Store) writeChunk(id string, offset, length int64, body io.Reader, signedHash string) (err error) {
	file, err := os.OpenFile(s.uploadPath(id), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < offset {
		return fmt.Errorf("upload %s lost bytes on disk", id)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(file, hash), body, length); err != nil {
		var pathError *fs.PathError
		if errors.As(err, &pathError) {
			return err // Writing failed, not receiving.
		}
		return fmt.Errorf("%w: %w", ErrChunkIncomplete, err)
	}
	if hex.EncodeToString(hash.Sum(nil)) != signedHash {
		return ErrChunkHashMismatch
	}
	return file.Sync()
}

// CompleteUpload checks the whole file and makes it available. It may be repeated.
func (s *Store) CompleteUpload(ctx context.Context, owner, id string, now time.Time) (Artifact, Upload, error) {
	unlock, err := s.uploads.lock(ctx, id)
	if err != nil {
		return Artifact{}, Upload{}, err
	}
	defer unlock()
	upload, err := s.ownedUpload(ctx, owner, id, now)
	if err != nil {
		return Artifact{}, upload, err
	}
	// Checking a large file takes a while. The work is useful even if the client gives up.
	ctx = context.WithoutCancel(ctx)
	switch upload.Status {
	case "failed":
		return Artifact{}, upload, ErrUploadClosed
	case statusReceiving:
		return Artifact{}, upload, ErrUploadIncomplete
	case statusComplete:
		s.files.Lock()
		defer s.files.Unlock()
		artifact, err := s.Artifact(ctx, upload.SHA256)
		if err == nil {
			err = renewArtifact(ctx, s.db, upload.SHA256, now)
		}
		return artifact, upload, err
	}

	// After a crash between moving the file and saving the result, it is already in place.
	temporary, final := s.uploadPath(id), s.artifactPath(upload.SHA256)
	source := temporary
	if _, err := os.Stat(temporary); errors.Is(err, fs.ErrNotExist) {
		source = final
	}
	hash, pieces, err := hashFile(source, upload.Size)
	if err != nil {
		return Artifact{}, upload, err
	}
	if hash != upload.SHA256 {
		return Artifact{}, upload, errors.Join(ErrUploadHashMismatch, s.closeUpload(ctx, id, "failed"))
	}

	// Two users may finish the same content at once, or cleanup may delete an older copy.
	s.files.Lock()
	defer s.files.Unlock()
	if source == temporary {
		if err := moveFile(temporary, final); err != nil {
			return Artifact{}, upload, err
		}
	}
	artifact, err := s.saveArtifact(ctx, owner, upload, pieces, now)
	if err != nil {
		return Artifact{}, upload, err
	}
	upload.Status = statusComplete
	return artifact, upload, nil
}

func (s *Store) saveArtifact(ctx context.Context, owner string, upload Upload, pieces []string, now time.Time) (Artifact, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Artifact{}, err
	}
	defer tx.Rollback()
	encoded, err := json.Marshal(pieces)
	if err != nil {
		return Artifact{}, err
	}
	// The first upload of the same content decides about name and type.
	result, err := tx.ExecContext(ctx, `
		INSERT INTO artifacts (sha256, size, filename, mime, piece_sha256_json, created_at, unused_since)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		upload.SHA256, upload.Size, upload.Filename, upload.MIME, string(encoded), now.UnixMilli(), now.UnixMilli())
	if err != nil {
		return Artifact{}, err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return Artifact{}, err
	}
	if added == 0 {
		err = renewArtifact(ctx, tx, upload.SHA256, now)
	} else {
		err = audit(ctx, tx, now, Desktop(owner), "artifact_create", details{"sha256": upload.SHA256})
	}
	if err != nil {
		return Artifact{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE uploads SET status = 'complete' WHERE id = ?", upload.ID); err != nil {
		return Artifact{}, err
	}
	artifact, err := artifactFrom(ctx, tx, upload.SHA256)
	if err != nil {
		return Artifact{}, err
	}
	return artifact, tx.Commit()
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// renewArtifact restarts the waiting time before an unused file is deleted.
func renewArtifact(ctx context.Context, db executor, hash string, now time.Time) error {
	_, err := db.ExecContext(ctx, "UPDATE artifacts SET unused_since = ? WHERE sha256 = ?", now.UnixMilli(), hash)
	return err
}

func artifactFrom(ctx context.Context, db querier, hash string) (Artifact, error) {
	artifact := Artifact{Declaration: Declaration{SHA256: hash}}
	var pieces string
	err := db.QueryRowContext(ctx, "SELECT size, filename, mime, piece_sha256_json FROM artifacts WHERE sha256 = ?", hash).
		Scan(&artifact.Size, &artifact.Filename, &artifact.MIME, &pieces)
	if errors.Is(err, sql.ErrNoRows) {
		return Artifact{}, ErrArtifactNotFound
	}
	if err != nil {
		return Artifact{}, err
	}
	return artifact, json.Unmarshal([]byte(pieces), &artifact.Pieces)
}

// Artifact describes a complete file.
func (s *Store) Artifact(ctx context.Context, hash string) (Artifact, error) {
	return artifactFrom(ctx, s.db, hash)
}

// OpenArtifact opens a complete file for reading. Deleting it does not disturb open readers.
func (s *Store) OpenArtifact(ctx context.Context, hash string) (Artifact, *os.File, error) {
	artifact, err := s.Artifact(ctx, hash)
	if err != nil {
		return Artifact{}, nil, err
	}
	file, err := os.Open(s.artifactPath(hash))
	if errors.Is(err, fs.ErrNotExist) {
		// Either it was deleted just now, or the disk lost a file that the database knows.
		if _, again := s.Artifact(ctx, hash); errors.Is(again, ErrArtifactNotFound) {
			return Artifact{}, nil, ErrArtifactNotFound
		}
	}
	return artifact, file, err
}

// ExpireUploads closes uploads without recent activity and returns how many.
func (s *Store) ExpireUploads(ctx context.Context, now time.Time) (int, error) {
	expired, err := s.strings(ctx,
		"SELECT id FROM uploads WHERE status IN ('receiving', 'awaiting_completion') AND expires_at <= ?", now.UnixMilli())
	if err != nil {
		return 0, err
	}
	count := 0
	for _, id := range expired {
		closed, err := s.expireUpload(ctx, id, now)
		if err != nil {
			return count, err
		}
		if closed {
			count++
		}
	}
	return count, nil
}

func (s *Store) expireUpload(ctx context.Context, id string, now time.Time) (bool, error) {
	unlock, err := s.uploads.lock(ctx, id)
	if err != nil {
		return false, err
	}
	defer unlock()
	// A chunk may have arrived since the list was read.
	upload, err := scanUpload(s.db.QueryRowContext(ctx, uploadColumns+" WHERE id = ?", id))
	if err != nil || upload.ExpiresAt > now.UnixMilli() || upload.Status != statusReceiving && upload.Status != statusAwaiting {
		return false, err
	}
	return true, s.closeUpload(ctx, id, "expired")
}

// DeleteUnusedArtifacts deletes files that no release has used for a week and returns how many.
func (s *Store) DeleteUnusedArtifacts(ctx context.Context, now time.Time) (int, error) {
	const unused = " unused_since <= ? AND NOT EXISTS (SELECT 1 FROM release_artifacts WHERE release_artifacts.sha256 = artifacts.sha256)"
	before := now.Add(-unusedLifetime).UnixMilli()
	hashes, err := s.strings(ctx, "SELECT sha256 FROM artifacts WHERE"+unused, before)
	if err != nil {
		return 0, err
	}
	deleteOne := func(hash string) (bool, error) {
		s.files.Lock()
		defer s.files.Unlock()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, "DELETE FROM artifacts WHERE sha256 = ? AND"+unused, hash, before)
		if err != nil {
			return false, err
		}
		if deleted, err := result.RowsAffected(); err != nil || deleted == 0 {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM uploads WHERE expected_sha256 = ? AND status = 'complete'", hash); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, removeIfExists(s.artifactPath(hash))
	}
	count := 0
	for _, hash := range hashes {
		deleted, err := deleteOne(hash)
		if deleted {
			count++
		}
		if err != nil {
			return count, err
		}
	}
	return count, nil
}

func (s *Store) strings(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		result = append(result, text)
	}
	return result, rows.Err()
}
