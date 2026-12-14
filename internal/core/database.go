package core

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const busyTimeout = 5 * time.Second

// Two connections switching a new file to WAL at the same time deadlock on its lock, and SQLite
// answers SQLITE_BUSY at once instead of waiting for the busy timeout. So a new database is
// written where no one else sees it and only then linked to its path.
func createIfMissing(path string, write func(*sql.Tx) error) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	draft, err := os.CreateTemp(filepath.Dir(path), ".draft-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(draft.Name()) }()
	if err := draft.Close(); err != nil {
		return err
	}
	if err := writeInTransaction(draft.Name(), write); err != nil {
		return err
	}
	if err := os.Link(draft.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

func writeInTransaction(path string, write func(*sql.Tx) error) (err error) {
	db, err := sql.Open("sqlite", (&url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     path,
		RawQuery: fmt.Sprintf("_pragma=busy_timeout(%d)&_pragma=journal_mode(WAL)&_txlock=immediate",
			busyTimeout.Milliseconds()),
	}).String())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := write(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

func openForWriting(path string, busy time.Duration) (*sql.DB, error) {
	return sql.Open("sqlite", (&url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     path,
		RawQuery: fmt.Sprintf("_pragma=busy_timeout(%d)&_txlock=immediate", busy.Milliseconds()),
	}).String())
}

func switchToWAL(db *sql.DB, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		_, err := db.Exec(`PRAGMA journal_mode = WAL`)
		switch {
		case !isBusy(err):
			return err
		case time.Now().After(deadline):
			return fmt.Errorf("the project database is busy being created; gave up after %v: %w", limit, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isBusy(err error) bool {
	var sqliteError *sqlite.Error
	return errors.As(err, &sqliteError) && sqliteError.Code()&0xff == sqlite3.SQLITE_BUSY
}
