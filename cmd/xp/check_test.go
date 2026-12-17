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

func TestCheckListsAllThatIsToCorrectInTheProjectWithExitStatusOneAndWritesNothing(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	problems := projectToCorrect(t, checkout)
	root := recordPath("")
	before := gittest.Git(t, root, "log", "--format=%H") + gittest.Git(t, root, "status", "--porcelain")

	asText, stderr, status := runXP(t, checkout, "check")
	asJSON, _, jsonStatus := runXP(t, checkout, "check", "--project", "feature-a", "--output", "json")

	if want := "Project feature-a\n" + problems; asText != want || stderr != "" || status != 1 {
		t.Errorf("xp check: printed\n%s\nerror output %q, exit status %d; want\n%s\nnothing and 1", asText, stderr, status, want)
	}
	answer := decode(t, asJSON)
	if found, _ := answer["problems"].([]any); answer["project"] != "feature-a" || len(found) != 2 || jsonStatus != 1 {
		t.Errorf("xp check --output json: printed %s, exit status %d; want the two problems and 1", asJSON, jsonStatus)
	}
	if after := gittest.Git(t, root, "log", "--format=%H") + gittest.Git(t, root, "status", "--porcelain"); after != before {
		t.Errorf("the repository of the records went from\n%s\nto\n%s", before, after)
	}
}

func TestCheckOfAProjectWithNothingToCorrectSaysSoInOneSentenceWithExitStatusZero(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "check")

	if want := "There is nothing to correct in the records of project feature-a.\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp check: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}
	if asJSON := decode(t, mustRun(t, checkout, "check", "--output", "json")); len(asJSON) != 2 || asJSON["problems"] == nil {
		t.Errorf("xp check --output json printed %v, want the project and an empty list", asJSON)
	}
}

func TestCheckSaysWhatToThinkAboutBelowWhatIsToCorrectAndDoesNotFailForIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "It works.", "--priority", "high", "--depends-on", "1", "Story two")
	proposal := "1 is normal, but is needed by 2 (high); raise 1 or lower 2"
	toThinkAbout := "\nTo think about:\n  " + proposal + "\n"

	alone := mustRun(t, checkout, "check")
	asJSON := decode(t, mustRun(t, checkout, "check", "--output", "json"))
	mustRun(t, checkout, "create", "iteration", "Second")
	replaceInFile(t, recordPath("feature-a/it02/iteration.md"), "status: open", "status: opened")
	both, _, status := runXP(t, checkout, "check")

	if want := "There is nothing to correct in the records of project feature-a.\n" + toThinkAbout; alone != want {
		t.Errorf("xp check printed\n%s\nwant\n%s", alone, want)
	}
	if found, _ := asJSON["proposals"].([]any); len(found) != 1 || found[0] != proposal {
		t.Errorf("xp check --output json printed %v, want the proposal", asJSON)
	}
	if !strings.Contains(both, "\nTo correct by hand:\n") || !strings.HasSuffix(both, toThinkAbout) || status != 1 {
		t.Errorf("xp check: printed\n%s\nexit status %d; want what is to correct, then\n%s\nand 1", both, status, toThinkAbout)
	}
}

func TestCheckIsNotHeldBackByABrokenFileOfTheProject(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	if err := os.WriteFile(recordPath("feature-a/project.md"), []byte("no fields"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, status := runXP(t, checkout, "check")

	if !strings.Contains(stdout, recordPath("feature-a/project.md")+":1: the file must start with a line ---") || stderr != "" || status != 1 {
		t.Errorf("xp check: printed %q, error output %q, exit status %d; want the file of the project to correct, nothing and 1", stdout, stderr, status)
	}
}

func TestEachAdviceForAnOpenItemInAClosedIterationCorrectsIt(t *testing.T) {
	move := []string{"move", "--iteration", "2", "1"}
	finish := []string{"status", "1", "done"}
	discard := []string{"status", "--reason", "Not wanted", "1", "discarded"}
	for state, c := range map[string]struct {
		says    string
		advices map[string][][]string
	}{
		"pending": {
			"finish it, discard it or move it to an open iteration, or open the iteration again in its file\n",
			map[string][][]string{"finish": {finish}, "discard": {discard}, "move": {move}, "open again": nil},
		},
		"in_progress": {
			"finish it, discard it, or put it back to pending and then move it to an open iteration, or open the iteration again in its file\n",
			map[string][][]string{"finish": {finish}, "discard": {discard}, "move": {{"status", "1", "pending"}, move}, "open again": nil},
		},
	} {
		for advice, commands := range c.advices {
			t.Run(state+", "+advice, func(t *testing.T) {
				gittest.IsolateFromTheUser(t)
				checkout := gittest.NewCheckout(t, origin)
				projectWithAStory(t, checkout, "feature-a")
				mustRun(t, checkout, "create", "iteration", "Second")
				if state != "pending" {
					mustRun(t, checkout, "status", "1", state)
				}
				iteration := recordPath("feature-a/it01/iteration.md")
				replaceInFile(t, iteration, "status: open", "status: closed\nending: ended\nreason: Not wanted")

				if found, _, _ := runXP(t, checkout, "check"); !strings.Contains(found, "the story is "+state+", but iteration 1 is closed; "+c.says) {
					t.Errorf("xp check printed\n%s\nwant it to say %q", found, c.says)
				}
				for _, command := range commands {
					mustRun(t, checkout, command...)
				}
				if commands == nil {
					replaceInFile(t, iteration, "status: closed", "status: open")
				}

				mustRun(t, checkout, "check")
			})
		}
	}
}

func TestAnItemDiscardedInAFinishedIterationIsCorrectedInTheFileOfTheIteration(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	iteration := recordPath("feature-a/it01/iteration.md")
	replaceInFile(t, iteration, "status: open", "status: closed\nending: finished")
	mustRun(t, checkout, "status", "--reason", "Not wanted", "1", "discarded")

	found, _, status := runXP(t, checkout, "check")

	want := "Project feature-a\n\nTo correct by hand:\n  " + recordPath("feature-a/it01/S001.md") +
		": the story is discarded, but iteration 1 ended as finished; write ending: ended, and a reason, in the file of the iteration\n"
	if found != want || status != 1 {
		t.Errorf("xp check: printed\n%s\nexit status %d; want\n%s\nand 1", found, status, want)
	}
	replaceInFile(t, iteration, "ending: finished", "ending: ended\nreason: Not wanted")
	mustRun(t, checkout, "check")
}
