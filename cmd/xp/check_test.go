package main_test

import (
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Iteration 1 is closed by hand with story 1 pending; iteration 2 has story 2, right, and story 3, whose
// status cannot be read.
func projectToCorrect(t *testing.T, checkout string) (problems string) {
	t.Helper()
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "Story two")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "It works.", "Story three")
	replaceInFile(t, recordPath("feature-a/it01/iteration.md"), "status: open", "status: closed\nending: finished")
	replaceInFile(t, recordPath("feature-a/it02/S003.md"), "status: pending", "status: waiting")
	return "\nTo correct by hand:\n" +
		"  " + recordPath("feature-a/it02/S003.md") + `:3: the field "status" is "waiting"; write pending, in_progress, done, discarded or deleted` + "\n" +
		"  " + recordPath("feature-a/it01/S001.md") + ": the story is pending, but iteration 1 is closed; finish it, discard it or move it to an open iteration, " +
		"or open the iteration again in its file\n"
}

func replaceInFile(t *testing.T, file, old, with string) {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(content), old, with, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheTablesMarkInTheRowTheItemThatHasSomethingToCorrect(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	problems := projectToCorrect(t, checkout)

	items := mustRun(t, checkout, "list", "items")
	iteration := mustRun(t, checkout, "show", "iteration", "1")
	backlog := mustRun(t, checkout, "backlog")

	if want := "Project feature-a\n\n" +
		"NUMBER  TYPE   ITERATION  PRIORITY  STATUS  ESTIMATE  TITLE        NEEDS\n" +
		"1 !     story  1          normal    ready   2         Story one\n" +
		"2       story  2          normal    ready   -         Story two\n" +
		"3 !     story  2          normal    -       -         Story three\n" + problems; items != want {
		t.Errorf("xp list items printed\n%s\nwant\n%s", items, want)
	}
	if !strings.Contains(iteration, "\n1 !  ") {
		t.Errorf("xp show iteration 1 printed\n%s\nwant story 1 marked", iteration)
	}
	if !strings.Contains(backlog, "\n  2       normal ") || !strings.Contains(backlog, "\n  3 !     normal ") || !strings.HasSuffix(backlog, problems) {
		t.Errorf("xp backlog printed\n%s\nwant story 3 marked, and story 2 not", backlog)
	}
}
