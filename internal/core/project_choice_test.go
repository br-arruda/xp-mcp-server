package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestWithNoProjectTheErrorSaysToCreateOne(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), "create one") {
		t.Errorf("CreateIteration() error = %v, want one saying to create a project", err)
	}
	assertNothingUnder(t, home)
}

func TestWithMoreThanOneOpenProjectAndNoLabelTheOpenOnesAreListed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-b")
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `"feature-a", "feature-b"`) {
		t.Errorf("CreateIteration() error = %v, want one listing the open projects", err)
	}
	for _, project := range []string{"feature-a", "feature-b"} {
		database := databaseOf(home, project)
		if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
			t.Errorf("iterations of %s = %+v, want none", project, stored)
		}
	}
}

func TestAProjectGivenByItsLabelIsUsedEvenWithOthersOpen(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createProject(t, workspace, "feature-b")

	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Label: "1", Title: "First"}); err != nil {
		t.Fatalf("CreateIteration() error = %v", err)
	}

	for project, want := range map[string]int{"feature-a": 0, "feature-b": 1} {
		database := databaseOf(home, project)
		if stored := storedRecords(t, database, "iteration"); len(stored) != want {
			t.Errorf("iterations of %s = %+v, want %d", project, stored, want)
		}
	}
}

func TestAProjectLabelThatDoesNotExistIsRefused(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Project: "feature-z", Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `project "feature-z" does not exist`) {
		t.Errorf("CreateIteration() error = %v, want one saying project \"feature-z\" does not exist", err)
	}
	database := databaseOf(home, "feature-a")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
		t.Errorf("iterations of feature-a = %+v, want none", stored)
	}
}

func TestAFolderWithoutADatabaseOrADatabaseWithoutAProjectRecordIsNotAProject(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	if err := os.MkdirAll(filepath.Dir(databaseOf(home, "no-database")), 0o700); err != nil {
		t.Fatal(err)
	}
	leaveDatabase(t, databaseOf(home, "empty"), nil)
	leaveDatabase(t, databaseOf(home, "unrelated"), []string{`CREATE TABLE unrelated (id INTEGER)`})
	leaveDatabase(t, databaseOf(home, "no-record"), []string{
		`CREATE TABLE records (id INTEGER PRIMARY KEY, type TEXT NOT NULL, label TEXT NOT NULL,
			title TEXT, status TEXT NOT NULL, parent INTEGER, position INTEGER, created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL, closed_at TEXT, document TEXT NOT NULL)`,
	})
	createProject(t, workspace, "feature-a")

	if _, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"}); err != nil {
		t.Fatalf("CreateIteration() error = %v, want the only real project to be used", err)
	}
	_, err := workspace.CreateIteration(core.NewIteration{Project: "no-record", Label: "1", Title: "First"})
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("CreateIteration() in a folder without a project record error = %v, want it not to exist", err)
	}
}

func TestAProjectRecordedForAnotherHostIsNotChosen(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	createProject(t, openWorkspace(t, checkout), "feature-a")
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@other.example:acme/sample.git")
	workspace := openWorkspace(t, checkout)

	_, withoutLabel := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})
	_, withLabel := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "1", Title: "First"})

	if withoutLabel == nil || !strings.Contains(withoutLabel.Error(), "no open project") {
		t.Errorf("CreateIteration() without a label error = %v, want one saying there is no open project", withoutLabel)
	}
	if withLabel == nil || !strings.Contains(withLabel.Error(), "example.com") || !strings.Contains(withLabel.Error(), "other.example") {
		t.Errorf("CreateIteration() with the label of the project error = %v, want one naming both hosts", withLabel)
	}
	database := databaseOf(home, "feature-a")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
		t.Errorf("iterations of feature-a = %+v, want none", stored)
	}
}

func TestAProjectRecordWithoutTheHostOrThePathOfItsRepositoryIsLeftOutWithoutALabelAndNamedAsIncompleteWithIt(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	for folder, document := range map[string]string{
		"no-host": `{"repository": {"path": "acme/sample"}}`,
		"no-path": `{"repository": {"host": "example.com"}}`,
		"empty":   `{}`,
	} {
		leaveDatabase(t, databaseOf(home, folder), []string{
			`CREATE TABLE records (id INTEGER PRIMARY KEY, type TEXT NOT NULL, label TEXT NOT NULL,
				title TEXT, status TEXT NOT NULL, parent INTEGER, position INTEGER, created_at TEXT NOT NULL,
				updated_at TEXT NOT NULL, closed_at TEXT, document TEXT NOT NULL)`,
			`INSERT INTO records (type, label, status, created_at, updated_at, document)
				VALUES ('project', '` + folder + `', 'open', '', '', '` + document + `')`,
		})
	}
	createProject(t, workspace, "feature-a")

	if _, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"}); err != nil {
		t.Errorf("CreateIteration() error = %v, want the only complete project to be used", err)
	}
	for _, folder := range []string{"no-host", "no-path", "empty"} {
		_, err := workspace.CreateIteration(core.NewIteration{Project: folder, Label: "1", Title: "First"})
		want := `the project record in the folder "` + folder + `" is incomplete: it lacks the host or the path of its repository`
		if err == nil || err.Error() != want {
			t.Errorf("CreateIteration() in %s error = %v, want %q", folder, err, want)
		}
	}
}

func TestAFolderWhoseDatabaseCannotBeReadAffectsOnlyItsOwnProject(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	leaveNotADatabase(t, databaseOf(home, "not-a-database"))
	if err := os.MkdirAll(databaseOf(home, "a-directory"), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "1", Title: "First"}); err != nil {
		t.Errorf("CreateIteration() in feature-a error = %v, want it created", err)
	}
	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "2", Title: "Second"}); err != nil {
		t.Errorf("CreateIteration() in feature-a error = %v, want it created", err)
	}
	for _, unreadable := range []string{"not-a-database", "a-directory"} {
		_, err := workspace.CreateIteration(core.NewIteration{Project: unreadable, Label: "1", Title: "First"})
		prefix := `project "` + unreadable + `" cannot be read: `
		if err == nil || !strings.HasPrefix(err.Error(), prefix) || len(err.Error()) == len(prefix) {
			t.Errorf("CreateIteration() in %s error = %v, want one starting with %q and giving the cause", unreadable, err, prefix)
		}
	}
	if stored := storedRecords(t, databaseOf(home, "feature-a"), "iteration"); len(stored) != 2 {
		t.Errorf("iterations of feature-a = %+v, want two", stored)
	}
}

func TestWithoutALabelAFolderThatCannotBeToldApartRefusesTheChoiceNamingTheFolder(t *testing.T) {
	for _, folder := range []struct {
		name, why string
		leave     func(t *testing.T, home string)
	}{
		{"not-a-database", `project "not-a-database" cannot be read: `, func(t *testing.T, home string) {
			leaveNotADatabase(t, databaseOf(home, "not-a-database"))
		}},
		{"feature-a-backup", `the folder "feature-a-backup" holds the record of project "feature-a"`, func(t *testing.T, home string) {
			copyFile(t, databaseOf(home, "feature-a"), databaseOf(home, "feature-a-backup"))
		}},
	} {
		t.Run(folder.name, func(t *testing.T) {
			home := gittest.IsolateFromTheUser(t)
			workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
			createProject(t, workspace, "feature-a")
			folder.leave(t, home)
			want := `cannot tell whether the folder "` + folder.name + `" is an open project`

			_, withoutLabel := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})
			_, withLabel := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "2", Title: "Second"})

			if withoutLabel == nil || !strings.Contains(withoutLabel.Error(), want) || !strings.Contains(withoutLabel.Error(), folder.why) {
				t.Errorf("CreateIteration() without a label error = %v, want one containing %q and %q", withoutLabel, want, folder.why)
			}
			if withLabel != nil {
				t.Errorf("CreateIteration() in feature-a error = %v, want it created", withLabel)
			}
			if stored := storedRecords(t, databaseOf(home, "feature-a"), "iteration"); len(stored) != 1 || stored[0].Label != "2" {
				t.Errorf("iterations of feature-a = %+v, want only 2", stored)
			}
		})
	}
}

func TestACopyOfAProjectFolderUnderAnotherNameIsNotAProject(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	copyFile(t, databaseOf(home, "feature-a"), databaseOf(home, "feature-a-backup"))
	before := projectRecords(t, databaseOf(home, "feature-a-backup"))
	want := `the folder "feature-a-backup" holds the record of project "feature-a"`

	_, backupLabel := workspace.CreateIteration(core.NewIteration{Project: "feature-a-backup", Label: "2", Title: "Second"})
	_, originalLabel := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "3", Title: "Third"})
	_, created := workspace.CreateProject("feature-a-backup")

	if originalLabel != nil {
		t.Errorf("CreateIteration() in feature-a error = %v, want it created", originalLabel)
	}
	if backupLabel == nil || !strings.Contains(backupLabel.Error(), want) {
		t.Errorf("CreateIteration() in feature-a-backup error = %v, want one containing %q", backupLabel, want)
	}
	if created == nil || !strings.Contains(created.Error(), want) {
		t.Errorf("CreateProject(feature-a-backup) error = %v, want one containing %q", created, want)
	}
	if stored := storedRecords(t, databaseOf(home, "feature-a"), "iteration"); len(stored) != 1 {
		t.Errorf("iterations of feature-a = %+v, want 3 only", stored)
	}
	if stored := storedRecords(t, databaseOf(home, "feature-a-backup"), "iteration"); len(stored) != 0 {
		t.Errorf("iterations of the copy = %+v, want none", stored)
	}
	if after := projectRecords(t, databaseOf(home, "feature-a-backup")); len(after) != 1 || after[0] != before[0] {
		t.Errorf("project records of the copy = %+v, want only %+v", after, before[0])
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	content, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	copyBytes(t, content, to)
}

func leaveNotADatabase(t *testing.T, path string) {
	t.Helper()
	copyBytes(t, []byte("This text is not a database, but it is long enough to look like one.\n"), path)
}

func copyBytes(t *testing.T, content []byte, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, content, 0o600); err != nil {
		t.Fatal(err)
	}
}
