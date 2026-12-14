package core

import (
	"context"
	"database/sql"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAWriteTransactionUsesWALABusyTimeoutAndHoldsTheWriteLockFromItsStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp.db")

	err := writeInTransaction(path, func(tx *sql.Tx) error {
		var journalMode string
		var busyMillis int64
		if err := tx.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
			return err
		}
		if err := tx.QueryRow(`PRAGMA busy_timeout`).Scan(&busyMillis); err != nil {
			return err
		}
		if journalMode != "wal" || busyMillis != busyTimeout.Milliseconds() {
			t.Errorf("journal_mode = %q, busy_timeout = %d ms, want wal and %d ms",
				journalMode, busyMillis, busyTimeout.Milliseconds())
		}
		if !anotherWriterIsRefused(t, path) {
			t.Error("another writer could start while this transaction had not written yet")
		}
		return nil
	})

	if err != nil {
		t.Fatal(err)
	}
}

func anotherWriterIsRefused(t *testing.T, path string) bool {
	t.Helper()
	other, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: path, RawQuery: "_txlock=immediate"}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := other.Close(); err != nil {
			t.Error(err)
		}
	}()
	tx, err := other.Begin()
	if err != nil {
		return true
	}
	if err := tx.Rollback(); err != nil {
		t.Error(err)
	}
	return false
}

func TestSwitchingANewFileToWALGivesUpAfterTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp.db")
	blocker, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: path}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, blocker)
	lock, err := blocker.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, lock)
	if _, err := lock.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	db, err := openForWriting(path, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)

	started := time.Now()
	err = switchToWAL(db, 200*time.Millisecond)
	elapsed := time.Since(started)

	if err == nil || !strings.Contains(err.Error(), "the project database is busy") || strings.Contains(err.Error(), "created") {
		t.Errorf("switchToWAL() error = %v, want one saying the database is busy, without claiming it is being created", err)
	}
	if elapsed < 200*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("switchToWAL() gave up after %v, want soon after 200ms", elapsed)
	}
}

func closeOrFail(t *testing.T, closer io.Closer) {
	t.Helper()
	if err := closer.Close(); err != nil {
		t.Error(err)
	}
}

func TestAReadingConnectionRefusesToWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp.db")
	if err := writeInTransaction(path, func(tx *sql.Tx) error {
		_, err := tx.Exec(schema)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	db, err := openForReading(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)

	_, err = db.Exec(`INSERT INTO records (type, label, status, created_at, updated_at, document)
		VALUES ('project', 'feature-a', 'open', '', '', '{}')`)

	if err == nil || !strings.Contains(err.Error(), "readonly") {
		t.Errorf("a write through the reading connection error = %v, want a read-only refusal", err)
	}
}

func TestAReadingConnectionWaitsForAConnectionThatHoldsTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp.db")
	blocker, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: path}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, blocker)
	if _, err := blocker.Exec(`CREATE TABLE records (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	lock, err := blocker.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, lock)
	if _, err := lock.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	released := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		_, err := lock.ExecContext(context.Background(), "COMMIT")
		released <- err
	}()

	err = readFrom(path, func(tx *sql.Tx) error {
		var count int
		return tx.QueryRow(`SELECT COUNT(*) FROM records`).Scan(&count)
	})

	if err != nil {
		t.Errorf("readFrom() error = %v, want it to wait until the database is released", err)
	}
	if err := <-released; err != nil {
		t.Fatal(err)
	}
}

func TestEveryReadOfAReaderSeesTheDatabaseAsItWasAtItsFirstRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "xp.db")
	insertProject := func() {
		t.Helper()
		if err := writeInTransaction(path, func(tx *sql.Tx) error {
			if _, err := tx.Exec(schema); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO records (type, label, status, created_at, updated_at, document)
				VALUES ('project', 'feature-a', 'open', '', '', '{}')`)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	insertProject()
	var before, after int

	err := readFrom(path, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT COUNT(*) FROM records`).Scan(&before); err != nil {
			return err
		}
		insertProject()
		return tx.QueryRow(`SELECT COUNT(*) FROM records`).Scan(&after)
	})

	if err != nil || before != 1 || after != before {
		t.Errorf("readFrom() error = %v, counted %d then %d records, want 1 both times", err, before, after)
	}
}
