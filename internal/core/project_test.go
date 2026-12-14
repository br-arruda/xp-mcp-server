package core_test

import (
	"database/sql"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	_ "modernc.org/sqlite"
)

func TestCreatingAProjectWritesItsRecordInADatabaseUnderHome(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace, err := core.OpenWorkspace(checkout)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}

	database := databaseOf(home, "feature-a")
	projects := projectRecords(t, database)
	want := projectRecord{Label: "feature-a", Status: "open", Host: "example.com", Path: "acme/sample"}
	if len(projects) != 1 || projects[0].withoutTimes() != want {
		t.Errorf("project records = %+v, want one %+v", projects, want)
	}
	if _, err := os.Stat(os.Getenv("XDG_DATA_HOME")); !os.IsNotExist(err) {
		t.Errorf("XDG_DATA_HOME was used: %v", err)
	}
}

func TestCreatingTheSameProjectAgainReusesItsDatabase(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	database := databaseOf(home, "feature-a")
	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}
	first := projectRecords(t, database)

	if _, err := workspace.CreateProject("feature-a"); err != nil {
		t.Fatalf("second CreateProject() error = %v", err)
	}

	if again := projectRecords(t, database); len(again) != 1 || again[0] != first[0] {
		t.Errorf("project records after the second run = %+v, want only %+v", again, first[0])
	}
}

func TestCreatingAProjectReturnsItsRecordAndCreatingItAgainReturnsTheSameOne(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	created, err := workspace.CreateProject("feature-a")
	if err != nil {
		t.Fatal(err)
	}
	again, err := workspace.CreateProject("feature-a")
	if err != nil {
		t.Fatal(err)
	}

	database := databaseOf(home, "feature-a")
	stored := projectRecords(t, database)[0]
	want := core.Project{ID: stored.ID, Label: "feature-a", Status: "open", CreatedAt: stored.CreatedAt}
	if created != want || again != want {
		t.Errorf("CreateProject() = %+v, then %+v, want %+v both times", created, again, want)
	}
}

func TestAProjectRecordedForAnotherHostIsNotReused(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	database := databaseOf(home, "feature-a")
	if _, err := openWorkspace(t, checkout).CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}
	before := projectRecords(t, database)
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@other.example:acme/sample.git")

	_, err := openWorkspace(t, checkout).CreateProject("feature-a")

	if err == nil || !strings.Contains(err.Error(), "example.com") || !strings.Contains(err.Error(), "other.example") {
		t.Errorf("CreateProject() error = %v, want one naming both hosts", err)
	}
	if after := projectRecords(t, database); len(after) != 1 || after[0] != before[0] {
		t.Errorf("project records = %+v, want only %+v", after, before[0])
	}
}

func TestALabelWithAccentsSpacesOrURLCharactersNamesItsOwnFolder(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	for _, label := range []string{"migração", "two words", "what?#100%"} {
		if _, err := workspace.CreateProject(label); err != nil {
			t.Errorf("CreateProject(%q) error = %v", label, err)
			continue
		}
		database := databaseOf(home, label)
		if projects := projectRecords(t, database); len(projects) != 1 || projects[0].Label != label {
			t.Errorf("project records of %q = %+v, want one with its label", label, projects)
		}
	}
}

func TestADatabaseLeftWithoutItsProjectRecordIsCompleted(t *testing.T) {
	for name, statements := range map[string][]string{
		"an empty file":                {},
		"a file never switched to WAL": {`CREATE TABLE unrelated (id INTEGER)`},
		"a WAL file with the schema and no project record": {
			`PRAGMA journal_mode = WAL`,
			`CREATE TABLE records (id INTEGER PRIMARY KEY, type TEXT NOT NULL, label TEXT NOT NULL,
				title TEXT, status TEXT NOT NULL, parent INTEGER, position INTEGER, created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL, closed_at TEXT, document TEXT NOT NULL)`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			database := databaseOf(home, "feature-a")
			leaveDatabase(t, database, statements)

			if _, err := workspace.CreateProject("feature-a"); err != nil {
				t.Fatalf("CreateProject() error = %v", err)
			}

			want := projectRecord{Label: "feature-a", Status: "open", Host: "example.com", Path: "acme/sample"}
			if projects := projectRecords(t, database); len(projects) != 1 || projects[0].withoutTimes() != want {
				t.Errorf("project records = %+v, want one %+v", projects, want)
			}
		})
	}
}

func leaveDatabase(t *testing.T, database string, statements []string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(database), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, db)
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

func TestALabelThatCannotBeAFolderNameCreatesNothing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	for _, label := range []string{"", "../escape", ".hidden"} {
		if _, err := workspace.CreateProject(label); err == nil {
			t.Errorf("CreateProject(%q) error = nil, want a refusal", label)
		}
	}

	assertNothingUnder(t, home)
}

func TestWithoutARepositoryNothingIsCreated(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)

	for _, dir := range []string{t.TempDir(), gittest.NewCheckout(t, "")} {
		if _, err := core.OpenWorkspace(dir); err == nil {
			t.Errorf("OpenWorkspace(%q) error = nil, want a refusal", dir)
		}
	}

	assertNothingUnder(t, home)
}

func assertNothingUnder(t *testing.T, home string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Errorf("something was created under %s: %v", home, err)
	}
}

func openWorkspace(t *testing.T, workingDir string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(workingDir)
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

type projectRecord struct {
	ID        int64
	Label     string
	Status    string
	Host      string
	Path      string
	CreatedAt string
}

func (r projectRecord) withoutTimes() projectRecord {
	r.ID, r.CreatedAt = 0, ""
	return r
}

func projectRecords(t *testing.T, database string) []projectRecord {
	t.Helper()
	if _, err := os.Stat(database); err != nil {
		t.Fatalf("database file: %v", err)
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: database, RawQuery: "mode=ro"}).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, db) })
	rows, err := db.Query(`SELECT id, label, status, document ->> '$.repository.host',
		document ->> '$.repository.path', created_at FROM records WHERE type = 'project'`)
	if err != nil {
		t.Fatal(err)
	}
	defer closeOrFail(t, rows)
	var records []projectRecord
	for rows.Next() {
		var r projectRecord
		if err := rows.Scan(&r.ID, &r.Label, &r.Status, &r.Host, &r.Path, &r.CreatedAt); err != nil {
			t.Fatal(err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return records
}

func closeOrFail(t *testing.T, closer io.Closer) {
	t.Helper()
	if err := closer.Close(); err != nil {
		t.Error(err)
	}
}

func TestWithoutHomeTheErrorSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	t.Setenv("HOME", "")

	_, err := core.OpenWorkspace(checkout)

	if err == nil || !strings.Contains(err.Error(), "HOME is not set") {
		t.Errorf("OpenWorkspace() error = %v, want one saying HOME is not set", err)
	}
}

func databaseOf(home, project string) string {
	return core.DatabasePath(home, "acme", "sample", project)
}

func TestCreatingAProjectWhoseFolderHoldsAnIncompleteProjectRecordSaysSo(t *testing.T) {
	for name, document := range map[string]string{
		"without the host": `{"repository": {"path": "acme/sample"}}`,
		"without the path": `{"repository": {"host": "example.com"}}`,
		"without either":   `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			leaveDatabase(t, databaseOf(home, "feature-a"), []string{
				`CREATE TABLE records (id INTEGER PRIMARY KEY, type TEXT NOT NULL, label TEXT NOT NULL,
					title TEXT, status TEXT NOT NULL, parent INTEGER, position INTEGER, created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL, closed_at TEXT, document TEXT NOT NULL)`,
				`INSERT INTO records (type, label, status, created_at, updated_at, document)
					VALUES ('project', 'feature-a', 'open', '', '', '` + document + `')`,
			})

			_, err := workspace.CreateProject("feature-a")

			want := `the project record in the folder "feature-a" is incomplete`
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("CreateProject() error = %v, want one containing %q", err, want)
			}
		})
	}
}
