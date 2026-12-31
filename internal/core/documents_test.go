package core_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// projectWithDocuments has them where the settings of a new project say.
func projectWithDocuments(t *testing.T) (workspace core.Workspace, checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	workspace = openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	for file, content := range map[string]string{
		"docs/project.md": "# Sample\n\nThe vision.\n", "docs/contract.md": "# Contract of the sample\r\n", "docs/other.md": "# Other\n",
		"docs/decisions/ADR-001-first.md": "# ADR-001 — First\n", "docs/decisions/ADR-012-second.md": "No title.\n", "docs/decisions/notes.txt": "a",
	} {
		writeIn(t, checkout, file, content)
	}
	return workspace, checkout
}

func writeIn(t *testing.T, folder, file, content string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(folder, filepath.FromSlash(file)), content)
}

func readDocuments(t *testing.T, workspace core.Workspace, name string) core.Documents {
	t.Helper()
	documents, err := workspace.ReadDocuments("", name)
	if err != nil {
		t.Fatalf("ReadDocuments(%q) error = %v", name, err)
	}
	return documents
}

func setPlace(t *testing.T, workspace core.Workspace, artifact, storage, path string) {
	t.Helper()
	change := core.SettingsChange{Artifact: artifact, Storage: storage, Path: path, Version: readSettings(t, workspace).Version}
	if _, err := workspace.ChangeSettings(change); err != nil {
		t.Fatal(err)
	}
}

func TestTheDocumentsAreListedWithTheirTitlesAndPathsAndTheFolderAndTheBranchTheyWereReadFrom(t *testing.T) {
	workspace, checkout := projectWithDocuments(t)
	gittest.Git(t, checkout, "checkout", "--quiet", "-b", "feature-a")

	listed := readDocuments(t, workspace, "")

	top := filepath.FromSlash(strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "--show-toplevel")))
	want := core.Documents{Project: "sample", Folder: top, Branch: "feature-a", Documents: []core.Document{
		{Name: "project", Artifact: "project_document", Title: "Sample", Path: "docs/project.md"},
		{Name: "ADR-001-first", Artifact: "decisions", Number: 1, Title: "ADR-001 — First", Path: "docs/decisions/ADR-001-first.md"},
		{Name: "ADR-012-second", Artifact: "decisions", Number: 12, Path: "docs/decisions/ADR-012-second.md"},
		{Name: "contract", Artifact: "contracts", Title: "Contract of the sample", Path: "docs/contract.md"},
	}}
	if !reflect.DeepEqual(listed, want) {
		t.Errorf("ReadDocuments() = %+v, want %+v", listed, want)
	}
}

func TestADocumentIsReadWholeByItsNameAndADecisionAlsoByItsNumber(t *testing.T) {
	workspace, _ := projectWithDocuments(t)
	for name, want := range map[string]string{
		"project": "# Sample\n\nThe vision.\n", "project_document": "# Sample\n\nThe vision.\n", "Contract.md": "# Contract of the sample\r\n", "contracts": "# Contract of the sample\r\n",
		"1": "# ADR-001 — First\n", "adr-1": "# ADR-001 — First\n", "ADR-012": "No title.\n", "ADR-012-second": "No title.\n",
	} {
		if read := readDocuments(t, workspace, name); len(read.Documents) != 1 || read.Documents[0].Text != want {
			t.Errorf("ReadDocuments(%q) = %+v, want the text %q", name, read, want)
		}
	}
	_, err := workspace.ReadDocuments("", "7")
	checkRefused(t, "ReadDocuments(7)", err, `there is no document "7"`, "project, ADR-001-first, ADR-012-second, contract")
}

func TestThePathOfASettingThatDoesNotExistIsSaid(t *testing.T) {
	workspace, checkout := projectWithDocuments(t)
	if err := os.Remove(filepath.Join(checkout, "docs", "contract.md")); err != nil {
		t.Fatal(err)
	}
	setPlace(t, workspace, "decisions", "repository", "adr/")

	listed := readDocuments(t, workspace, "")

	if len(listed.Documents) != 1 || len(listed.Missing) != 2 || !strings.HasPrefix(listed.Missing[0], "decisions: adr does not exist in ") ||
		!strings.HasPrefix(listed.Missing[1], "contracts: docs/contract.md does not exist in ") {
		t.Errorf("ReadDocuments() = %+v, want the project alone, and the two paths that do not exist", listed)
	}
	_, err := workspace.ReadDocuments("", "contract")
	checkRefused(t, "ReadDocuments(contract)", err, `there is no document "contract"`, "contracts: docs/contract.md does not exist in ")
}

func TestADocumentKeptAmongTheRecordsIsReadFromThem(t *testing.T) {
	workspace, _ := projectWithDocuments(t)
	setPlace(t, workspace, "contracts", "local", "rules/")
	writeByHand(t, "sample/rules/contract.md", "# Kept here\n")

	read := readDocuments(t, workspace, "contract")

	want := core.Document{Name: "contract", Artifact: "contracts", Title: "Kept here", Path: pathOf("sample/rules/contract.md"), Text: "# Kept here\n"}
	if len(read.Documents) != 1 || read.Documents[0] != want {
		t.Errorf("ReadDocuments() = %+v, want %+v", read, want)
	}
}

func TestNothingOutsideTheRepositoryOrTheRecordsIsRead(t *testing.T) {
	workspace, checkout := projectWithDocuments(t)
	writeIn(t, filepath.Dir(checkout), "secret.md", "# Secret\n")
	writeByHand(t, "secret.md", "# Secret\n")

	for _, storage := range []string{"repository", "local"} {
		writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nstorage:\n  project_document:\n    storage: "+storage+"\n    path: docs/../../secret.md\n---\n")
		if listed := readDocuments(t, workspace, ""); len(listed.Missing) != 1 || !strings.HasPrefix(listed.Missing[0], "project_document: ../secret.md ") {
			t.Errorf("with the storage %s, ReadDocuments() = %+v, want the project document not read, and said", storage, listed)
		}
	}
}

func TestALinkThatLeadsOutOfTheRepositoryIsNotFollowed(t *testing.T) {
	workspace, checkout := projectWithDocuments(t)
	outside := t.TempDir()
	writeIn(t, outside, "secret.md", "# Secret\n")
	link := filepath.Join(checkout, "docs", "decisions", "ADR-002-link.md")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), link); err != nil {
		t.Skip("this system makes no symbolic link here: ", err)
	}

	listed := readDocuments(t, workspace, "")

	if len(listed.Documents) != 4 || len(listed.Missing) != 1 || !strings.HasPrefix(listed.Missing[0], "decisions: docs/decisions/ADR-002-link.md cannot be read in ") {
		t.Errorf("ReadDocuments() = %+v, want what is behind the link not read, and said", listed)
	}
}

func TestInAWorktreeItsOwnDocumentsAreReadAndWithNoBranchTheCommitIsSaid(t *testing.T) {
	_, checkout := projectWithDocuments(t)
	gittest.Git(t, checkout, "add", ".")
	gittest.Git(t, checkout, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "documents")
	worktree := filepath.Join(t.TempDir(), "worktree")
	gittest.Git(t, checkout, "worktree", "add", "--quiet", "--detach", worktree)
	writeIn(t, worktree, "docs/contract.md", "# Of the worktree\n")

	read := readDocuments(t, openWorkspace(t, worktree), "contract")

	commit := strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "--short", "HEAD"))
	if read.Documents[0].Title != "Of the worktree" || filepath.Base(read.Folder) != "worktree" || read.Branch != "none, at the commit "+commit {
		t.Errorf("ReadDocuments() = %+v, want the contract of the worktree, at the commit %s", read, commit)
	}
}

func TestAPlaceThatTheSettingsDoNotSayWellIsToldBesideTheUsualOneThatIsRead(t *testing.T) {
	workspace, _ := projectWithDocuments(t)
	writeByHand(t, "sample/project.md", "---\nrepository: "+here+"\nstorage:\n  decisions:\n    storage: elsewhere\n    path: adr/\n---\n")

	if listed := readDocuments(t, workspace, ""); len(listed.Documents) != 4 || len(listed.Problems) != 1 || !strings.Contains(listed.Problems[0], "storage") {
		t.Errorf("ReadDocuments() = %+v, want the documents of the usual places and what to correct in the settings", listed)
	}
}

func TestTheDecisionZeroIsReadByItsNumber(t *testing.T) {
	workspace, checkout := projectWithDocuments(t)
	writeIn(t, checkout, "docs/decisions/0000-how-to-decide.md", "# How\n")

	for _, name := range []string{"0", "0000", "ADR-000"} {
		if read := readDocuments(t, workspace, name); len(read.Documents) != 1 || read.Documents[0].Title != "How" {
			t.Errorf("ReadDocuments(%q) = %+v, want the decision 0 alone", name, read)
		}
	}
}

func TestWithNoDocumentTheAnswerHasAnEmptyListAndNotNothing(t *testing.T) {
	if listed := readDocuments(t, newProject(t), ""); listed.Documents == nil || len(listed.Documents) > 0 || len(listed.Missing) != 3 {
		t.Errorf("ReadDocuments() = %+v, want an empty list and the three places", listed)
	}
}
