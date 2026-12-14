package core_test

import (
	"database/sql"
	"net/url"
	"testing"
)

type storedRecord struct {
	ID        int64
	Label     string
	Title     string
	Status    string
	Parent    int64
	Position  int64
	CreatedAt string
	Document  string
}

func storedRecords(t *testing.T, database, recordType string) []storedRecord {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database, RawQuery: "mode=ro"}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	rows, err := db.Query(`SELECT id, label, COALESCE(title, ''), status, COALESCE(parent, 0),
		COALESCE(position, 0), created_at, document FROM records WHERE type = ? ORDER BY id`, recordType)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, rows)
	var records []storedRecord
	for rows.Next() {
		var r storedRecord
		if err := rows.Scan(&r.ID, &r.Label, &r.Title, &r.Status, &r.Parent, &r.Position, &r.CreatedAt, &r.Document); err != nil {
			t.Fatal(err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return records
}

func setStatus(t *testing.T, database string, id int64, status string) {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	if _, err := db.Exec(`UPDATE records SET status = ? WHERE id = ?`, status, id); err != nil {
		t.Fatal(err)
	}
}
