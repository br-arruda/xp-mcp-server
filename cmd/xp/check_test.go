package main_test

import (
	"os"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Iteration 1 is closed by hand with story 1 pending; iteration 2 has story 2, right, and story 3, whose
// status cannot be read.
func projectToCorrect(t *testing.T, checkout string) (problems string) {
	t.Helper()
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story two")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story three")
	replaceInFile(t, recordPath("feature-a/iterations/01.md"), "status: open", "status: closed\nending: finished")
	replaceInFile(t, recordPath("feature-a/stories/S003.md"), "status: pending", "status: waiting")
	return "\n**To correct by hand:**\n\n- " +
		xp.Inline(recordPath("feature-a/stories/S003.md")+`:2: the field "status" is "waiting"; write pending, in_progress, done, discarded or deleted`) + "\n" +
		"- " + xp.Inline(recordPath("feature-a/stories/S001.md")+": the story is pending, but iteration 1 is closed; finish it, discard it or move it to an open iteration, "+
		"or open the iteration again in its file") + "\n"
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

	items := unpadded(mustRun(t, checkout, "list", "items"))
	iteration := unpadded(mustRun(t, checkout, "show", "iteration", "1"))
	backlog := unpadded(mustRun(t, checkout, "backlog"))

	if want := "# Project feature-a\n\n" +
		"| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 ! | story | 1 | normal | ready | 2 | Story one | |\n" +
		"| 2 | story | 2 | normal | ready | - | Story two | |\n" +
		"| 3 ! | story | 2 | normal | - | - | Story three | |\n" + problems; items != want {
		t.Errorf("xp list items printed\n%s\nwant\n%s", items, want)
	}
	if !strings.Contains(iteration, "\n| 1 ! |") {
		t.Errorf("xp show iteration 1 printed\n%s\nwant story 1 marked", iteration)
	}
	if !strings.Contains(backlog, "\n| 2 | S | normal |") || !strings.Contains(backlog, "\n| 3 ! | S | normal |") || !strings.HasSuffix(backlog, problems) {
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

	unjudged := "\nThe priorities and the dependencies are judged once the files above are right.\n"
	if want := "# Project feature-a\n" + problems + unjudged; asText != want || stderr != "" || status != 1 {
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
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "--priority", "high", "--depends-on", "1", "Story two")
	proposal := "1 is normal, but is needed by 2 (high); raise 1 or lower 2"
	toThinkAbout := "\n**To think about:**\n\n- " + proposal + "\n"

	alone := mustRun(t, checkout, "check")
	asJSON := decode(t, mustRun(t, checkout, "check", "--output", "json"))
	iteration := mustRun(t, checkout, "show", "iteration", "1")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story three")
	replaceInFile(t, recordPath("feature-a/iterations/02.md"), "status: open", "status: closed\nending: finished")
	both, _, status := runXP(t, checkout, "check")

	if want := "There is nothing to correct in the records of project feature-a.\n" + toThinkAbout; alone != want {
		t.Errorf("xp check printed\n%s\nwant\n%s", alone, want)
	}
	if !strings.HasSuffix(iteration, toThinkAbout) {
		t.Errorf("xp show iteration 1 printed\n%s\nwant it to end with\n%s", iteration, toThinkAbout)
	}
	if found, _ := asJSON["proposals"].([]any); len(found) != 1 || found[0] != proposal {
		t.Errorf("xp check --output json printed %v, want the proposal", asJSON)
	}
	if !strings.Contains(both, "\n**To correct by hand:**\n\n- ") || !strings.HasSuffix(both, toThinkAbout) || status != 1 {
		t.Errorf("xp check: printed\n%s\nexit status %d; want what is to correct, then\n%s\nand 1", both, status, toThinkAbout)
	}
}

func TestWhileAFileHasAProblemOneLineBelowItIsInPlaceOfWhatToThinkAbout(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "--priority", "low", "1")
	mustRun(t, checkout, "create", "iteration", "Second")
	replaceInFile(t, recordPath("feature-a/iterations/02.md"), "status: open", "status: opened")
	unjudged := "\nThe priorities and the dependencies are judged once the files above are right.\n"

	check, _, status := runXP(t, checkout, "check")
	asJSON, _, _ := runXP(t, checkout, "check", "--output", "json")
	broken := mustRun(t, checkout, "show", "iteration", "2")
	sound := mustRun(t, checkout, "show", "iteration", "1")

	for command, printed := range map[string]string{"check": check, "show iteration 2": broken} {
		if !strings.Contains(printed, "\n**To correct by hand:**\n\n- ") || !strings.HasSuffix(printed, unjudged) || strings.Contains(printed, "To think about") {
			t.Errorf("xp %s printed\n%s\nwant what is to correct, and then only\n%s", command, printed, unjudged)
		}
	}
	elsewhere := "\nThe priorities and the dependencies are judged once every file of the project is right; run `xp check`, which shows what to correct.\n"
	if !strings.HasSuffix(sound, elsewhere) || strings.Contains(sound, "To correct by hand") || strings.Contains(sound, "To think about") || status != 1 {
		t.Errorf("xp show iteration 1 printed\n%s\nwant it to end with\n%s; xp check ended with %d, want 1", sound, elsewhere, status)
	}
	if answer := decode(t, asJSON); len(answer) != 2 {
		t.Errorf("xp check --output json printed %s, want only the project and the problems", asJSON)
	}
}

// Story 1 is in iteration 1, and iteration 2 is open and empty, before the commands of each case.
func TestEachAdviceOfAProposalIsTakenByXPAndEndsIt(t *testing.T) {
	story := func(iteration string, flags ...string) []string {
		return append(append([]string{"create", "story", "--iteration", iteration, "--acceptance-criteria", "a"}, flags...), "a")
	}
	start := func(number string) []string { return []string{"status", number, "in_progress"} }
	move := func(number, iteration string) []string { return []string{"move", "--iteration", iteration, number} }
	dependOn := func(number, needed string) []string { return []string{"edit", "--depends-on", needed, number} }
	prioritize := func(number, priority string) []string { return []string{"edit", "--priority", priority, number} }
	discard := func(number string) []string { return []string{"status", "--reason", "a", number, "discarded"} }
	remove, finish := []string{"delete", "1"}, []string{"status", "--decisions", "none", "--result", "It is kept.", "1", "done"}
	later := [][]string{move("1", "2"), story("1", "--depends-on", "1")}
	for name, c := range map[string]struct {
		before   [][]string
		proposal string
		advices  [][]string
	}{
		"priority": {[][]string{story("1", "--depends-on", "1", "--priority", "high"), start("1"), start("2")},
			"1 is normal, but is needed by 2 (high); raise 1 or lower 2",
			[][]string{prioritize("1", "high"), prioritize("2", "normal")}},
		"circle": {[][]string{story("1", "--depends-on", "1"), dependOn("1", "2"), start("1"), start("2")},
			"1, 2 depend on each other in a circle; take out one of the dependencies between them",
			[][]string{dependOn("1", ""), dependOn("2", "")}},
		"discarded": {[][]string{story("1", "--depends-on", "1"), story("1"), discard("1")},
			"2 depends on 1, which was discarded; take 1 out of what 2 depends on, or put another in its place",
			[][]string{dependOn("2", ""), dependOn("2", "3")}},
		"deleted": {[][]string{story("1", "--depends-on", "1"), remove},
			"2 depends on 1, which was deleted; take 1 out of what 2 depends on, or recover 1",
			[][]string{dependOn("2", ""), {"recover", "1", "pending"}}},
		"deleted, of an iteration that closed": {[][]string{story("2", "--depends-on", "1"), remove, {"close", "iteration", "1"}},
			"2 depends on 1, which was deleted; take 1 out of what 2 depends on, or put another in its place",
			[][]string{dependOn("2", "")}},
		"deleted after it was discarded": {[][]string{story("1", "--depends-on", "1"), discard("1"), remove},
			"2 depends on 1, which was deleted; take 1 out of what 2 depends on, or put another in its place",
			[][]string{dependOn("2", "")}},
		"does not exist": {[][]string{story("1", "--depends-on", "40")},
			"2 depends on 40, which does not exist; take 40 out of what 2 depends on, or correct the number",
			[][]string{dependOn("2", ""), dependOn("2", "1")}},
		"later": {later,
			"2 is in iteration 1, but depends on 1, which is in iteration 2; move 2 to iteration 2, move 1 to iteration 1, or take 1 out of what 2 depends on",
			[][]string{move("2", "2"), move("1", "1"), dependOn("2", "")}},
		"later, and started": {append(later[:2:2], start("2")),
			"2 is in iteration 1, but depends on 1, which is in iteration 2; move 1 to iteration 1, or take 1 out of what 2 depends on",
			[][]string{move("1", "1"), dependOn("2", "")}},
		"later, where it was started": {append(later[:2:2], start("1")),
			"2 is in iteration 1, but depends on 1, which is in iteration 2; move 2 to iteration 2, or take 1 out of what 2 depends on",
			[][]string{move("2", "2"), dependOn("2", "")}},
		"later, and both started": {append(later[:2:2], start("1"), start("2")),
			"2 is in iteration 1, but depends on 1, which is in iteration 2; take 1 out of what 2 depends on",
			[][]string{dependOn("2", "")}},
		"started before": {[][]string{story("1", "--depends-on", "1"), start("2")},
			"2 is in progress, but depends on 1, which is not done; finish 1 first, or take it out of what 2 depends on",
			[][]string{finish, dependOn("2", "")}},
		"may leave": {[][]string{prioritize("1", "low")},
			"1 is low, and nothing open depends on it; it may leave iteration 1",
			[][]string{move("1", "2"), discard("1")}},
	} {
		for _, advice := range c.advices {
			t.Run(name+", "+strings.Join(advice, " "), func(t *testing.T) {
				gittest.IsolateFromTheUser(t)
				checkout := gittest.NewCheckout(t, origin)
				projectWithAStory(t, checkout, "feature-a")
				mustRun(t, checkout, "create", "iteration", "Second")
				for _, command := range c.before {
					mustRun(t, checkout, command...)
				}

				before := mustRun(t, checkout, "check")
				mustRun(t, checkout, advice...)
				after := mustRun(t, checkout, "check")

				// Without its advice, which may be another by then; but what left an iteration may leave the next one too.
				said, _, _ := strings.Cut(c.proposal, "; ")
				if name == "may leave" {
					said = c.proposal
				}
				if !strings.Contains(before, "\n- "+c.proposal+"\n") || strings.Contains(after, said) {
					t.Errorf("xp check printed\n%s\nand after the advice\n%s\nwant %q only in the first", before, after, c.proposal)
				}
			})
		}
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

	if !strings.Contains(stdout, xp.Inline(recordPath("feature-a/project.md")+":1: the file must start with a line ---")) || stderr != "" || status != 1 {
		t.Errorf("xp check: printed %q, error output %q, exit status %d; want the file of the project to correct, nothing and 1", stdout, stderr, status)
	}
}

func TestEachAdviceForAnOpenItemInAClosedIterationCorrectsIt(t *testing.T) {
	move := []string{"move", "--iteration", "2", "1"}
	finish := []string{"status", "--decisions", "none", "--result", "It is kept.", "1", "done"}
	discard := []string{"status", "--reason", "Not wanted", "1", "discarded"}
	for state, c := range map[string]struct {
		says    string
		advices map[string][][]string
	}{
		"pending": {
			"finish it, discard it or move it to an open iteration, or open the iteration again in its file",
			map[string][][]string{"finish": {finish}, "discard": {discard}, "move": {move}, "open again": nil},
		},
		"in_progress": {
			"finish it, discard it, or put it back to pending and then move it to an open iteration, or open the iteration again in its file",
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
				iteration := recordPath("feature-a/iterations/01.md")
				replaceInFile(t, iteration, "status: open", "status: closed\nending: ended\nreason: Not wanted")

				says := xp.Inline(recordPath("feature-a/stories/S001.md")+": the story is "+state+", but iteration 1 is closed; "+c.says) + "\n"
				if found, _, _ := runXP(t, checkout, "check"); !strings.Contains(found, says) {
					t.Errorf("xp check printed\n%s\nwant it to say %q", found, says)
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
	iteration := recordPath("feature-a/iterations/01.md")
	replaceInFile(t, iteration, "status: open", "status: closed\nending: finished")
	mustRun(t, checkout, "status", "--reason", "Not wanted", "1", "discarded")

	found, _, status := runXP(t, checkout, "check")

	want := "# Project feature-a\n\n**To correct by hand:**\n\n- " + xp.Inline(recordPath("feature-a/stories/S001.md")+
		": the story is discarded, but iteration 1 ended as finished; write ending: ended, and a reason, in the file of the iteration") + "\n"
	if found != want || status != 1 {
		t.Errorf("xp check: printed\n%s\nexit status %d; want\n%s\nand 1", found, status, want)
	}
	replaceInFile(t, iteration, "ending: finished", "ending: ended\nreason: Not wanted")
	mustRun(t, checkout, "check")
}
