// Package store owns the hub's SQLite database.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var embedded embed.FS

type Store struct {
	db *sql.DB
}

// Open opens or creates dataDir/hub.db and brings its tables up to date.
func Open(ctx context.Context, dataDir string) (*Store, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return open(ctx, dataDir, migrations)
}

func open(ctx context.Context, dataDir string, migrations fs.FS) (*Store, error) {
	// The database contains account data, so only the hub's own user may read it.
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data folder: %w", err)
	}
	path, err := filepath.Abs(filepath.Join(dataDir, "hub.db"))
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	// These settings apply to every connection in the pool. Transactions take the write lock
	// at the start, so that two of them can never both read first and then conflict.
	options := url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: options.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Ready reports whether the database can be read.
func (s *Store) Ready(ctx context.Context) error {
	var one int
	return s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE false").Scan(&one)
}

// migrate applies the numbered files that the database does not have yet, each in its own
// transaction. SQLite's user_version records how many have been applied.
func migrate(ctx context.Context, db *sql.DB, migrations fs.FS) error {
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return err
	}
	for index, name := range names {
		if want := fmt.Sprintf("%04d_", index+1); len(name) < len(want) || name[:len(want)] != want {
			return fmt.Errorf("migration %s: expected a name starting with %s", name, want)
		}
	}
	for {
		done, err := migrateNext(ctx, db, migrations, names)
		if err != nil || done {
			return err
		}
	}
}

func migrateNext(ctx context.Context, db *sql.DB, migrations fs.FS, names []string) (done bool, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("open database: %w", err)
	}
	defer tx.Rollback()

	var applied int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
		return false, fmt.Errorf("read database version: %w", err)
	}
	if applied > len(names) {
		return false, fmt.Errorf("database version %d is newer than this hub supports (%d)", applied, len(names))
	}
	if applied == len(names) {
		return true, nil
	}
	name := names[applied]
	script, err := fs.ReadFile(migrations, name)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, string(script)); err != nil {
		return false, fmt.Errorf("migration %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", applied+1)); err != nil {
		return false, fmt.Errorf("migration %s: %w", name, err)
	}
	return false, tx.Commit()
}
