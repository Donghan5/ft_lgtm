// Package shorturl stores the short ID to CID mapping in a SQLite file (application.md §9, rules/security.md X4).
package shorturl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"

	"ft_lgtm/backend/internal/run"
)

const (
	fileMode = 0o600
	schema   = `CREATE TABLE IF NOT EXISTS short_urls (short_id TEXT NOT NULL UNIQUE, cid TEXT NOT NULL) STRICT`
)

// Store opens its file on first use and tries again on the next use after a failure, so the backend also starts and
// recovers without it (application.md §9.2).
type Store struct {
	path             string
	busyTimeout      time.Duration
	onCleanupFailure func(context.Context)
	logger           *slog.Logger
	// turn guards db. It is a channel because waiting for it ends with the caller's context.
	turn chan struct{}
	db   *sql.DB
}

// New returns a store for a database file. It does not touch the file. onCleanupFailure counts a file, directory or
// database that fails to close while the store opens (rules/clean-code.md R6); nil counts nothing.
func New(path string, busyTimeout time.Duration, onCleanupFailure func(context.Context), logger *slog.Logger) *Store {
	return &Store{path: path, busyTimeout: busyTimeout, onCleanupFailure: onCleanupFailure, logger: logger,
		turn: make(chan struct{}, 1)}
}

// Open opens the database unless it is open already.
func (s *Store) Open(ctx context.Context) error {
	_, err := s.database(ctx)
	return err
}

// Insert maps a new short ID to a CID, or returns run.ErrShortIDTaken and leaves the existing mapping as it is.
func (s *Store) Insert(ctx context.Context, shortID, cid string) error {
	db, err := s.database(ctx)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO short_urls (short_id, cid) VALUES (?, ?)`, shortID, cid)
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlitelib.SQLITE_CONSTRAINT_UNIQUE {
		return run.ErrShortIDTaken
	}
	if err != nil {
		return fmt.Errorf("insert mapping: %w", err)
	}
	return nil
}

// Lookup returns the CID of a short ID, or run.ErrShortIDUnknown.
func (s *Store) Lookup(ctx context.Context, shortID string) (string, error) {
	db, err := s.database(ctx)
	if err != nil {
		return "", err
	}
	var cid string
	err = db.QueryRowContext(ctx, `SELECT cid FROM short_urls WHERE short_id = ?`, shortID).Scan(&cid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", run.ErrShortIDUnknown
	}
	if err != nil {
		return "", fmt.Errorf("read mapping: %w", err)
	}
	return cid, nil
}

// Close closes the database. The caller has no operation in progress.
func (s *Store) Close() error {
	s.turn <- struct{}{}
	defer func() { <-s.turn }()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	if err != nil {
		return fmt.Errorf("close short URL store: %w", err)
	}
	return nil
}

func (s *Store) database(ctx context.Context) (*sql.DB, error) {
	select {
	case s.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the short URL store: %w", ctx.Err())
	}
	defer func() { <-s.turn }()
	if s.db != nil {
		return s.db, nil
	}
	db, err := s.openDatabase(ctx)
	if err != nil {
		return nil, fmt.Errorf("open short URL store: %w", err)
	}
	s.db = db
	return db, nil
}

// openDatabase allows one connection: SQLite has one writer, and waiting for the connection ends with the caller's
// context.
func (s *Store) openDatabase(ctx context.Context) (*sql.DB, error) {
	if err := s.restrictFile(ctx); err != nil {
		return nil, err
	}
	pragmas := url.Values{"_pragma": {fmt.Sprintf("busy_timeout(%d)", s.busyTimeout.Milliseconds())}}
	source := url.URL{Scheme: "file", Path: s.path, RawQuery: pragmas.Encode()}
	db, err := sql.Open("sqlite", source.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		s.closed(ctx, "database", db.Close())
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return db, nil
}

// restrictFile creates the database file with mode 0600, or gives an existing one that mode, before SQLite opens it.
// O_NONBLOCK keeps a FIFO at that path from blocking the start of the backend beyond any context.
func (s *Store) restrictFile(ctx context.Context) error {
	directory, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer func() { s.closed(ctx, "directory", directory.Close()) }()
	file, err := directory.OpenFile(filepath.Base(s.path), os.O_RDONLY|os.O_CREATE|syscall.O_NONBLOCK, fileMode)
	if err != nil {
		return err
	}
	defer func() { s.closed(ctx, "file", file.Close()) }()
	return restrictMode(file)
}

// closed logs and counts a resource that failed to close; the result of opening the store stays as it is.
func (s *Store) closed(ctx context.Context, resource string, err error) {
	if err == nil {
		return
	}
	s.logger.WarnContext(ctx, "short URL store resource not closed", slog.String("resource", resource),
		slog.String("error", err.Error()))
	if s.onCleanupFailure != nil {
		s.onCleanupFailure(ctx)
	}
}

func restrictMode(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file: %v", info.Name(), info.Mode())
	}
	return file.Chmod(fileMode)
}
