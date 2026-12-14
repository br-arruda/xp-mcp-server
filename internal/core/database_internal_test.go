package core

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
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
