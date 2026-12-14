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

func TestWithMoreThanOneOpenProjectAndNoNameTheOpenOnesAreListed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-b")
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `"feature-a", "feature-b"`) {
		t.Errorf("CreateIteration() error = %v, want one listing the open projects", err)
	}
	for _, project := range []string{"feature-a", "feature-b"} {
		database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", project, "xp.db")
		if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
			t.Errorf("iterations of %s = %+v, want none", project, stored)
		}
	}
}

func TestANamedProjectIsUsedEvenWithOthersOpen(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createProject(t, workspace, "feature-b")

	if _, err := workspace.CreateIteration(core.NewIteration{Project: "feature-b", Label: "1", Title: "First"}); err != nil {
		t.Fatalf("CreateIteration() error = %v", err)
	}

	for project, want := range map[string]int{"feature-a": 0, "feature-b": 1} {
		database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", project, "xp.db")
		if stored := storedRecords(t, database, "iteration"); len(stored) != want {
			t.Errorf("iterations of %s = %+v, want %d", project, stored, want)
		}
	}
}

func TestAProjectNameThatDoesNotExistIsRefused(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")

	_, err := workspace.CreateIteration(core.NewIteration{Project: "feature-z", Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), `project "feature-z" does not exist`) {
		t.Errorf("CreateIteration() error = %v, want one saying project \"feature-z\" does not exist", err)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
		t.Errorf("iterations of feature-a = %+v, want none", stored)
	}
}

func TestAFolderWithoutADatabaseOrADatabaseWithoutAProjectRecordIsNotAProject(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	repository := filepath.Join(home, ".local", "share", "xp", "acme", "sample")
	if err := os.MkdirAll(filepath.Join(repository, "no-database"), 0o700); err != nil {
		t.Fatal(err)
	}
	leaveDatabase(t, filepath.Join(repository, "empty", "xp.db"), nil)
	leaveDatabase(t, filepath.Join(repository, "unrelated", "xp.db"), []string{`CREATE TABLE unrelated (id INTEGER)`})
	leaveDatabase(t, filepath.Join(repository, "no-record", "xp.db"), []string{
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

	_, unnamed := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})
	_, named := workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: "1", Title: "First"})

	if unnamed == nil || !strings.Contains(unnamed.Error(), "no open project") {
		t.Errorf("CreateIteration() without a name error = %v, want one saying there is no open project", unnamed)
	}
	if named == nil || !strings.Contains(named.Error(), "example.com") || !strings.Contains(named.Error(), "other.example") {
		t.Errorf("CreateIteration() naming the project error = %v, want one naming both hosts", named)
	}
	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 0 {
		t.Errorf("iterations of feature-a = %+v, want none", stored)
	}
}

func TestAProjectRecordWithoutTheHostOrThePathOfItsRepositoryIsSkippedByTheListing(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	repository := filepath.Join(home, ".local", "share", "xp", "acme", "sample")
	for folder, document := range map[string]string{
		"no-host": `{"repository": {"path": "acme/sample"}}`,
		"no-path": `{"repository": {"host": "example.com"}}`,
		"empty":   `{}`,
	} {
		leaveDatabase(t, filepath.Join(repository, folder, "xp.db"), []string{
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
}
