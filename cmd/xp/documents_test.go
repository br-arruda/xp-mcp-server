package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheDocumentsOfTheCheckoutAreListedAndOneIsPrintedWhole(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	gittest.Git(t, checkout, "checkout", "--quiet", "-b", "feature-b")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "project.md"), "# Sample\n\nThe vision.\n")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "decisions", "ADR-006-mail.md"), "# ADR-006: Mail\n")
	folder := filepath.FromSlash(strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "--show-toplevel")))

	listed := unpadded(mustRun(t, checkout, "list", "documents"))
	for _, want := range []string{
		"# Project feature-a\n\n- **Folder:** ", "- **Branch:** feature-b\n\n",
		"| NAME | TITLE | PATH |\n| --- | --- | --- |\n| project | Sample | docs/project.md |\n| ADR-006-mail | ADR-006: Mail | docs/decisions/ADR-006-mail.md |\n",
		"\n**Not read:**\n\n- contracts: docs/contract.md does not exist in ",
	} {
		if !strings.Contains(listed, want) {
			t.Errorf("xp list documents printed\n%s\nwant %q", listed, want)
		}
	}
	for _, args := range [][]string{{"show", "document", "6"}, {"show", "--project", "feature-a", "document", "ADR-006-mail"}} {
		if got := mustRun(t, checkout, args...); got != "# ADR-006: Mail\n" {
			t.Errorf("xp %v printed %q, want the file as it is", args, got)
		}
	}
	if got := mustRun(t, checkout, "show", "document", "--output", "yaml", "project"); !strings.Contains(got, "branch: feature-b\n") || !strings.Contains(got, "The vision.") {
		t.Errorf("xp show document --output yaml printed %s, want the text and the branch", got)
	}
	stdout, stderr, status := runXP(t, checkout, "show", "document", "7")
	if want := `xp show: there is no document "7" in ` + folder + ", on the branch feature-b; there are project, ADR-006-mail\n"; stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
		t.Errorf("xp show document 7: printed %q, error output %q, exit status %d; want nothing, %q and 1", stdout, stderr, status, want)
	}
}

func TestShowDocumentSaysOnTheErrorOutputWhatIsWrongInTheSettingsThatSayWhereItIs(t *testing.T) {
	for name, c := range map[string]struct {
		settings, text string
		status         int
	}{
		"a place that is none": {"---\nrepository: example.com/acme/sample\nstorage:\n  contracts:\n    storage: locale\n    path: rules/\n---\n", "# Contract\n", 0},
		// Nothing says then of which repository the documents are.
		"broken YAML": {"---\nrepository: example.com/acme/sample\nstorage: \"local\n---\n", "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n")
			gittest.WriteFile(t, recordPath("feature-a/project.md"), c.settings)

			stdout, stderr, status := runXP(t, checkout, "show", "document", "contract")
			if stdout != c.text || !strings.Contains(stderr, "project.md:") || status != c.status {
				t.Errorf("xp show document contract: printed %q, error output %q, exit status %d; want %q, what to correct and %d", stdout, stderr, status, c.text, c.status)
			}
			if _, stderr, _ := runXP(t, checkout, "show", "document", "decision"); !strings.Contains(stderr, "project.md") {
				t.Errorf("xp show document decision: error output %q, want also what to correct", stderr)
			}
		})
	}
}

func TestAProjectStartsInARepositoryWithNoRemoteAndGoesOnAfterItGetsOne(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n")

	mustRun(t, checkout, "create", "project", "-o", "acme", "notes")
	mustRun(t, checkout, "create", "iteration", "First")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- It works.", "One")
	if got := mustRun(t, checkout, "show", "document", "contract"); got != "# Contract\n" {
		t.Errorf("xp show document contract printed %q, want the file", got)
	}
	gittest.Git(t, checkout, "remote", "add", "origin", origin)
	if _, stderr, status := runXP(t, checkout, "show", "document", "contract"); status != 1 || !strings.Contains(stderr, "run xp use <project>") {
		t.Errorf("xp show document after the origin came: error output %q, exit status %d; want what to run", stderr, status)
	}
	mustRun(t, checkout, "use", "notes")

	if got := mustRun(t, checkout, "show", "document", "contract"); got != "# Contract\n" {
		t.Errorf("xp show document contract after xp use printed %q, want the file", got)
	}
	mustRun(t, checkout, "status", "1", "in_progress")
	if shown := mustRun(t, checkout, "show", "1"); !strings.Contains(shown, "example.com/acme/sample") {
		t.Errorf("the story that started is %q, want it with the repository", shown)
	}
}

func TestTwoProjectsOfARepositoryWithNoRemoteReadTheSameDocuments(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n")
	mustRun(t, checkout, "create", "project", "-o", "acme", "notes")
	mustRun(t, checkout, "create", "project", "-o", "acme", "second")

	for _, label := range []string{"notes", "second"} {
		if got := mustRun(t, checkout, "show", "document", "-p", label, "contract"); got != "# Contract\n" {
			t.Errorf("xp show document -p %s contract printed %q, want the file", label, got)
		}
	}
}
