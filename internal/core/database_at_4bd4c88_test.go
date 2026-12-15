package core_test

import (
	"database/sql"
	"net/url"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// The file was written by the code of commit 4bd4c88, before items had a version, through its
// CreateProject, CreateIteration, CreateStory, CreateSpike and ChangeItemStatus.
const databaseAt4bd4c88 = "testdata/database-at-4bd4c88.db"

func TestADatabaseWrittenBeforeVersionsIsReadAndEditedLosingNothing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	database := databaseOf(home, "feature-a")
	copyFile(t, databaseAt4bd4c88, database)
	before := everyRecord(t, database)
	read := map[string]core.Item{}
	for _, label := range []string{"1", "2", "3", "4", "S1", "S2"} {
		read[label] = readItem(t, workspace, label)
		if read[label].Version == "" {
			t.Errorf("ReadItem(%s) = %+v, want it with a version", label, read[label])
		}
	}

	edited, err := workspace.ChangeItem(core.ItemChange{
		Label: "2", Version: read["2"].Version, Title: "Started story, renamed", Document: map[string]any{"points": float64(8)},
	})
	if err != nil {
		t.Fatalf("ChangeItem() error = %v", err)
	}

	want := read["2"]
	want.Title, want.UpdatedAt, want.Version = "Started story, renamed", edited.UpdatedAt, edited.Version
	want.Document = map[string]any{"acceptance_criteria": []any{"It starts."}, "points": float64(8)}
	if want.StartedBy != "agent 7" || !reflect.DeepEqual(edited, want) {
		t.Errorf("ChangeItem() = %+v, want %+v, still started by \"agent 7\"", edited, want)
	}
	after := everyRecord(t, database)
	for id, record := range before {
		if id != edited.ID && after[id] != record {
			t.Errorf("record %d = %s after the edit, want it untouched: %s", id, after[id], record)
		}
	}
	if len(after) != len(before) {
		t.Errorf("%d records after the edit, want the %d of before", len(after), len(before))
	}
	backlog := readBacklog(t, workspace, "")
	if len(backlog.Iterations) != 2 || backlog.Iterations[0].DiscardedItems != 1 || backlog.Iterations[1].DoneItems != 1 {
		t.Errorf("ReadBacklog() = %+v, want both iterations with their closed items counted", backlog)
	}
	for _, label := range []string{"1", "3", "4", "S1", "S2"} {
		if again := readItem(t, workspace, label); !reflect.DeepEqual(again, read[label]) {
			t.Errorf("ReadItem(%s) = %+v after the edit, want %+v", label, again, read[label])
		}
	}
}

func everyRecord(t *testing.T, database string) map[int64]string {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database, RawQuery: "mode=ro"}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	rows, err := db.Query(`SELECT id, json_array(type, label, title, status, parent, position,
		created_at, updated_at, closed_at, document) FROM records`)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, rows)
	records := map[int64]string{}
	for rows.Next() {
		var id int64
		var record string
		if err := rows.Scan(&id, &record); err != nil {
			t.Fatal(err)
		}
		records[id] = record
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return records
}

func TestADatabaseWrittenAt4bd4c88DeletesAndRecoversItsItemsWithoutAMigration(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	database := databaseOf(home, "feature-a")
	copyFile(t, databaseAt4bd4c88, database)
	before := everyRecord(t, database)
	read := map[string]core.Item{}
	for _, label := range []string{"1", "2", "3", "4", "S1", "S2"} {
		read[label] = readItem(t, workspace, label)
		if _, err := workspace.DeleteItem(core.ItemLabels{Label: label}); err != nil {
			t.Fatalf("DeleteItem(%s) error = %v", label, err)
		}
	}

	if deleted, err := workspace.ReadDeletedItems("", ""); err != nil || len(deleted.Items) != 6 {
		t.Errorf("ReadDeletedItems() = %+v, %v; want the 6 items", deleted, err)
	}
	for label, item := range read {
		recovered, err := workspace.RecoverItem(core.ItemRecovery{Label: label, Status: item.Status})
		if err != nil || !reflect.DeepEqual(recovered, item) {
			t.Errorf("RecoverItem(%s) = %+v, %v; want %+v", label, recovered, err, item)
		}
	}
	if after := everyRecord(t, database); !reflect.DeepEqual(after, before) {
		t.Errorf("records after deleting and recovering every item = %v, want them as before: %v", after, before)
	}
}
