package core

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const busyTimeout = 5 * time.Second

// Every write creates what the schema lacks, so that a database written before an index existed gains
// it without a migration. Readers cannot, because they open the database read-only.
const schema = `
CREATE TABLE IF NOT EXISTS records (
	id INTEGER PRIMARY KEY,
	type TEXT NOT NULL,
	label TEXT NOT NULL,
	title TEXT,
	status TEXT NOT NULL,
	parent INTEGER REFERENCES records (id),
	position INTEGER,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	closed_at TEXT,
	document TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS item_label ON records (label) WHERE type IN ('story', 'spike');
CREATE UNIQUE INDEX IF NOT EXISTS iteration_label ON records (parent, label) WHERE type = 'iteration'`

func writeInTransaction(path string, write func(*sql.Tx) error) (err error) {
	db, err := openForWriting(path, busyTimeout)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := switchToWAL(db, busyTimeout); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(schema); err != nil {
		return errors.Join(err, tx.Rollback())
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

func readFrom(path string, read func(*sql.Tx) error) (err error) {
	db, err := openForReading(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tx.Rollback()) }()
	return read(tx)
}

func openForReading(path string) (*sql.DB, error) {
	return sql.Open("sqlite", (&url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     path,
		RawQuery: fmt.Sprintf("mode=ro&_pragma=busy_timeout(%d)", busyTimeout.Milliseconds()),
	}).String())
}

// Two connections switching a brand-new file to WAL at the same time deadlock on its lock, and
// SQLite answers SQLITE_BUSY at once instead of waiting for the busy timeout. Only this switch is
// tried again; once the file is in WAL, the busy timeout alone makes writers wait their turn.
func switchToWAL(db *sql.DB, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		_, err := db.Exec(`PRAGMA journal_mode = WAL`)
		switch {
		case !isBusy(err):
			return err
		case time.Now().After(deadline):
			return fmt.Errorf("the project database is busy; gave up switching it to WAL after %v: %w", limit, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isBusy(err error) bool {
	var sqliteError *sqlite.Error
	return errors.As(err, &sqliteError) && sqliteError.Code()&0xff == sqlite3.SQLITE_BUSY
}
