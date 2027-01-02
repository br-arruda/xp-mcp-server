package gitstore_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	projectFile = "sample/project.md"
	ownDocument = "sample/docs/project.md"
	decision    = "sample/docs/decisions/001-one.md"
	// The skill writes it beside the project document.
	conventions = "sample/docs/frontend.md"
	// Its documents live among the records, as the ones of a project with no repository.
	amongTheRecords = "---\nstorage:\n  project_document:\n    storage: local\n    path: docs/project.md\n  decisions:\n    storage: local\n    path: docs/decisions/\n" +
		"  contracts:\n    storage: repository\n    path: contracts/\n---\n"
)

func TestTheDocumentsAmongTheRecordsThatChangedByHandAreCommittedByTheNextWrite(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, ".gitignore", "*.draft.md\n")
	gittest.Git(t, root, "add", "projects/.gitignore")
	commitByPerson(t, root, "projects/.gitignore")
	mustWrite(t, store, "settings", projectFile, amongTheRecords)
	byHand(t, root, ownDocument, "# The project\n")
	byHand(t, root, decision, "# One\n")
	byHand(t, root, "sample/docs/decisions/002.draft.md", "# Two\n")
	byHand(t, root, conventions, "# Conventions\n")
	byHand(t, root, "sample/contracts/contract.md", "# In the repository of the code, say the settings\n")
	byHand(t, root, "sample/notes.md", "mine\n")

	mustWrite(t, store, "one", story, before+"1\n")

	checkCommits(t, root, "one M "+story, "sample: docs/decisions/001-one.md, docs/frontend.md, docs/project.md changed by hand A "+decision+" A "+conventions+" A "+ownDocument)
	const ofNoDestination = "?? projects/sample/contracts/contract.md\n?? projects/sample/notes.md\n"
	checkStatus(t, root, ofNoDestination)

	byHand(t, root, ownDocument, "# The project, corrected\n")
	if err := os.Remove(filepath.Join(root, "projects", decision)); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, store, "two", story, before+"2\n")

	checkCommits(t, root, "two M "+story, "sample: docs/decisions/001-one.md, docs/project.md changed by hand D "+decision+" M "+ownDocument)
	checkStatus(t, root, ofNoDestination)
}

func TestOfAProjectDocumentInTheFolderOfTheProjectOnlyTheFileIsCommitted(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "settings", projectFile, "---\nstorage:\n  project_document:\n    storage: local\n    path: vision.md\n---\n")
	byHand(t, root, "sample/vision.md", "# The project\n")
	byHand(t, root, "sample/notes.md", "mine\n")
	byHand(t, root, "sample/drafts/one.md", "mine\n")

	mustWrite(t, store, "one", story, before+"1\n")

	checkCommits(t, root, "one M "+story, "sample: vision.md changed by hand A sample/vision.md")
	checkStatus(t, root, "?? projects/sample/drafts/one.md\n?? projects/sample/notes.md\n")
}

func TestTheDocumentsAmongTheRecordsGoApartFromTheSettings(t *testing.T) {
	store, root := sample(t)
	byHand(t, root, projectFile, amongTheRecords)
	byHand(t, root, ownDocument, "# The project\n")

	mustWrite(t, store, "one", story, before+"1\n")

	checkCommits(t, root, "one M "+story, "sample: docs/project.md changed by hand A "+ownDocument, "sample: project.md changed by hand M "+projectFile)
}

func TestASecretInADocumentAmongTheRecordsIsNotCommittedAndNothingIsLost(t *testing.T) {
	store, root, _ := withHooks(t)
	mustWrite(t, store, "settings", projectFile, amongTheRecords)
	const text = "# The project\n\n" + gittest.Secret + "\n"
	byHand(t, root, ownDocument, text)

	checkHooksRefuse(t, root, write(store, "one", story, before+"1\n"), filepath.Join(root, ofRepository, ownDocument)+":3: ", "changed by hand", "take it out")

	checkContent(t, root, ownDocument, text)
	checkContent(t, root, story, before)
}

// Both have a project whose documents live among the records.
func twoHostsWithDocuments(t *testing.T) (here, there host) {
	t.Helper()
	here, there, _ = twoHosts(t)
	mustWrite(t, here.Store, "settings", projectFile, amongTheRecords)
	here.mustExchange(t)
	there.mustExchange(t)
	return here, there
}

func TestTheDocumentsAmongTheRecordsGoFromOneHostToTheOther(t *testing.T) {
	here, there := twoHostsWithDocuments(t)
	byHand(t, here.root, ownDocument, "# The project\n\nfirst\n\nmiddle\n\nlast\n")
	byHand(t, here.root, decision, "# One\n")
	here.mustSync(t)
	there.mustSync(t)
	checkContent(t, there.root, decision, "# One\n")

	byHand(t, here.root, ownDocument, "# The project\n\nfirst, here\n\nmiddle\n\nlast\n")
	byHand(t, there.root, ownDocument, "# The project\n\nfirst\n\nmiddle\n\nlast, there\n")
	here.mustSync(t)
	there.mustSync(t)
	here.mustSync(t)

	checkContent(t, here.root, ownDocument, "# The project\n\nfirst, here\n\nmiddle\n\nlast, there\n")
	checkSame(t, here, there)
}

func TestADocumentThatTwoHostsWroteWithoutSeeingEachOtherIsSolvedAsAnyConflict(t *testing.T) {
	here, there := twoHostsWithDocuments(t)
	byHand(t, here.root, ownDocument, "# Here\n")
	here.mustSync(t)
	byHand(t, there.root, ownDocument, "# There\n")

	out := there.Sync()

	path := filepath.Join(there.root, "projects", ownDocument)
	if len(out.Conflicts) != 1 || out.Conflicts[0] != path || !strings.Contains(out.Reason, "projects/"+ownDocument+" changed here and on another host") {
		t.Fatalf("Sync() = %+v, want the conflict of %s, told by its path", out, path)
	}
	checkContent(t, there.root, ownDocument, "<<<<<<< this host\n# There\n=======\n# Here\n>>>>>>> another host\n")
	byHand(t, there.root, ownDocument, "# Here and there\n")
	there.mustSync(t)
	here.mustSync(t)
	checkContent(t, here.root, ownDocument, "# Here and there\n")
	checkSame(t, here, there)
}

// The two dates would be joined in a record, where xp writes them.
func TestADocumentNamedAsTheFileOfAProjectIsNotJoinedAsOne(t *testing.T) {
	here, there := twoHostsWithDocuments(t)
	dated := func(date string) string { return "---\nupdated_at: " + date + "\n---\n# The project\n" }
	byHand(t, here.root, ownDocument, dated("2026-12-01"))
	here.mustSync(t)
	there.mustSync(t)
	byHand(t, here.root, ownDocument, dated("2026-12-02"))
	byHand(t, there.root, ownDocument, dated("2026-12-03"))
	here.mustSync(t)

	if out := there.Sync(); len(out.Conflicts) != 1 {
		t.Errorf("Sync() = %+v, want a conflict in the lines of the two", out)
	}
}

func TestADocumentIsNotOneOfTheRecordsWithAWrongName(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "settings", projectFile, strings.ReplaceAll(amongTheRecords, "docs/decisions/", "./"))
	byHand(t, root, "sample/stories/S2.md", before)
	byHand(t, root, "sample/002-two.md", "# Two\n")

	mustWrite(t, store, "one", story, before+"1\n")

	checkCommits(t, root, "one M "+story, "sample: 002-two.md changed by hand A sample/002-two.md")
	checkStatus(t, root, "?? projects/sample/stories/S2.md\n")
}
