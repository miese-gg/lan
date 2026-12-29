package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// hashFile returns the hash of the first size bytes and of each piece in one pass. Later bytes
// can only be the remains of an interrupted chunk, which cannot exist once all have arrived.
func hashFile(path string, size int64) (whole string, pieces []string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", nil, err
	}
	if info.Size() != size {
		return "", nil, fmt.Errorf("%s has %d bytes instead of %d", path, info.Size(), size)
	}
	total := sha256.New()
	buffer := make([]byte, PieceSize)
	for remaining := size; remaining > 0; {
		piece := buffer[:min(remaining, PieceSize)]
		if _, err := io.ReadFull(file, piece); err != nil {
			return "", nil, err
		}
		total.Write(piece)
		sum := sha256.Sum256(piece)
		pieces = append(pieces, hex.EncodeToString(sum[:]))
		remaining -= int64(len(piece))
	}
	return hex.EncodeToString(total.Sum(nil)), pieces, nil
}

// moveFile replaces target and makes sure that the move survives a power failure.
func moveFile(source, target string) error {
	if err := os.Rename(source, target); err != nil {
		return err
	}
	folder, err := os.Open(filepath.Dir(target))
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

func removeIfExists(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// keyedLock lets one caller at a time work on the same key.
type keyedLock struct {
	mutex sync.Mutex
	held  map[string]*heldLock
}

type heldLock struct {
	free  chan struct{} // holds one token while nobody has the lock
	users int
}

func (l *keyedLock) lock(ctx context.Context, key string) (unlock func(), err error) {
	l.mutex.Lock()
	if l.held == nil {
		l.held = map[string]*heldLock{}
	}
	entry := l.held[key]
	if entry == nil {
		entry = &heldLock{free: make(chan struct{}, 1)}
		entry.free <- struct{}{}
		l.held[key] = entry
	}
	entry.users++
	l.mutex.Unlock()

	leave := func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		if entry.users--; entry.users == 0 {
			delete(l.held, key)
		}
	}
	select {
	case <-entry.free:
		return func() { entry.free <- struct{}{}; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
