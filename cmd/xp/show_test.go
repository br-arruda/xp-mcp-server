package main_test

import (
	"reflect"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const wholeText = "Before any heading.\n\n## Context\n\nIt was slow.\n\n### Since when\n\nThe first\trelease.\n\n" +
	"## Result\n\nIt is fast.\n\n## Acceptance criteria\n\nIt works.\n\n## Notes, by hand\n\n- One.\n"

func TestShowPrintsWhatARecordIsAndThenAllItsTextInTheOrderOfTheFile(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story, iteration := recordPath("feature-a/stories/S001.md"), recordPath("feature-a/iterations/01.md")
	changeBody(t, story, wholeText)
	changeBody(t, iteration, "## Review\n\nReviewed\tup to 1a2b3c4.\n")

	shown := mustRun(t, checkout, "show", "1")
	edited := mustRun(t, checkout, "edit", "--points", "2", "1")
	shownIteration := mustRun(t, checkout, "show", "iteration", "1")

	want := "# Story 1: Story one\n\n- **Iteration:** 1\n- **Status:** pending\n- **Points:** 2\n- **File:** " + xp.Inline(story) + "\n\n" + wholeText
	if shown != want || edited != want {
		t.Errorf("xp show 1 printed\n%s\nand xp edit\n%s\nwant both\n%s", shown, edited, want)
	}
	if want := "\n| 1 | story | normal | ready | 2 | Story one | |\n\n"; !strings.HasPrefix(shownIteration, "# Iteration 1: First\n\n- **Status:** open\n") ||
		!strings.Contains(unpadded(shownIteration), want) || !strings.HasSuffix(shownIteration, "\n\n## Review\n\nReviewed\tup to 1a2b3c4.\n") {
		t.Errorf("xp show iteration 1 printed\n%s\nwant its state, its items and then its text", shownIteration)
	}
}

func TestShowPrintsThatThereWereNoDecisionsAlsoWhenAFieldSaysSo(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")

	shown := mustRun(t, checkout, "show", "1")

	if strings.Count(shown, "\n## Decisions\n\nnone\n") != 1 || strings.Count(shown, "\n## Result\n\nIt is kept.\n") != 1 {
		t.Errorf("xp show 1 printed\n%s\nwant the decisions, none, and the result, each once", shown)
	}
}

func TestShowForAProgramHasAlsoTheSectionsThatHaveNoFieldOfTheirOwn(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	changeBody(t, recordPath("feature-a/stories/S001.md"), wholeText)
	changeBody(t, recordPath("feature-a/iterations/01.md"), "## Review\n\nReviewed.\n")
	section := func(heading, text string) any { return map[string]any{"heading": heading, "text": text} }

	for _, format := range []string{"json", "yaml"} {
		story := decodeOutput(t, format, mustRun(t, checkout, "show", "--output", format, "1"))
		iteration := decodeOutput(t, format, mustRun(t, checkout, "show", "iteration", "--output", format, "1"))

		want := []any{map[string]any{"text": "Before any heading."}, section("Context", "It was slow.\n\n### Since when\n\nThe first\trelease."), section("Notes, by hand", "- One.")}
		if story["result"] != "It is fast." || story["acceptance_criteria"] != "It works." || !reflect.DeepEqual(story["other_sections"], want) {
			t.Errorf("xp show --output %s answered %v, want the fields as before and the other sections %v", format, story, want)
		}
		if want := []any{section("Review", "Reviewed.")}; !reflect.DeepEqual(iteration["other_sections"], want) {
			t.Errorf("xp show iteration --output %s answered %v, want the sections %v", format, iteration, want)
		}
	}
}

func TestOnlyTheSectionsNamedArePrintedBelowTheTitle(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	mustRun(t, checkout, "edit", "settings", "--heading", "Outcome", "result")
	changeBody(t, recordPath("feature-a/stories/S001.md"), strings.Replace(wholeText, "## Result", "## Outcome", 1))
	changeBody(t, recordPath("feature-a/iterations/01.md"), "## Goal\n\nSpeed.\n\n## Review\n\nReviewed.\n\n## Outcome\n\nFast.\n")
	const story, iteration = "# Story 1: Story one\n", "# Iteration 1: First\n"

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"--only", "result", "1"}, story + "\n## Outcome\n\nIt is fast.\n"},
		{[]string{"--only", "outcome", "1"}, story + "\n## Outcome\n\nIt is fast.\n"},
		{[]string{"--only", "acceptance-criteria, RESULT", "1"}, story + "\n## Outcome\n\nIt is fast.\n\n## Acceptance criteria\n\nIt works.\n"},
		{[]string{"--only", "result,outcome", "1"}, story + "\n## Outcome\n\nIt is fast.\n"},
		{[]string{"--only", "acceptance_criteria", "story", "1"}, story + "\n## Acceptance criteria\n\nIt works.\n"},
		{[]string{"--only", "notes, by hand", "1"}, story + "\n## Notes, by hand\n\n- One.\n"},
		{[]string{"iteration", "--only", "goal,review", "1"}, iteration + "\n## Goal\n\nSpeed.\n\n## Review\n\nReviewed.\n"},
		{[]string{"--only", "result", "iteration", "1"}, iteration + "\n## Outcome\n\nFast.\n"},
	} {
		if shown := mustRun(t, checkout, append([]string{"show"}, run.args...)...); shown != run.want {
			t.Errorf("xp show %q printed\n%s\nwant\n%s", run.args, shown, run.want)
		}
	}
}

func TestANameThatIsOfNoSectionIsRefusedWithTheOnesThereAre(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	changeBody(t, recordPath("feature-a/stories/S001.md"), wholeText)

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"show", "--only", "result,findings", "1"}, `xp show: story 1 has no section "findings"; it has "Context", "Result", "Acceptance criteria", "Notes, by hand"` + "\n"},
		{[]string{"show", "iteration", "--only", "review", "1"}, `xp show: iteration 1 has no section "review", nor any other` + "\n"},
	} {
		if stdout, stderr, status := runXP(t, checkout, run.args...); stdout != "" || stderr != run.want || status != 1 {
			t.Errorf("xp %q: printed %q, error output %q, exit status %d; want nothing, %q and 1", run.args, stdout, stderr, status, run.want)
		}
	}
}

func TestANameIsNotSaidToBeOfNoSectionWhenTheFileCannotBeRead(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	writeFile(t, recordPath("feature-a/stories/S001.md"), "No fields."+storyText)

	_, stderr, status := runXP(t, checkout, "show", "--only", "result", "1")

	if want := "xp show: the sections of story 1 cannot be read; xp show 1 says what to correct in its file\n"; stderr != want || status != 1 {
		t.Errorf("xp show --only: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestAFileWithNoSectionIsNotSaidToBeUnreadableForWhatIsWrongInItsFieldsOrInAnotherFile(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	fields, _ := splitRecord(t, story)
	writeFile(t, story, strings.Replace(fields, "pending", "waiting", 1))

	_, ofIteration, _ := runXP(t, checkout, "show", "iteration", "--only", "review", "1")
	_, ofStory, _ := runXP(t, checkout, "show", "--only", "result", "1")

	if want := `xp show: iteration 1 has no section "review", nor any other` + "\n"; ofIteration != want {
		t.Errorf("xp show iteration --only with a story to correct: error output %q, want %q", ofIteration, want)
	}
	if want := `xp show: story 1 has no section "result", nor any other` + "\n"; ofStory != want {
		t.Errorf("xp show --only of a story with a wrong status: error output %q, want %q", ofStory, want)
	}
}

func TestOnlyTheSectionsOfAFileWithSomethingToCorrectStillSayWhat(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	changeBody(t, story, storyText+"\n## Acceptance criteria\n\nAgain.\n")

	shown := mustRun(t, checkout, "show", "--only", "acceptance-criteria", "1")

	if !strings.Contains(shown, "Again.\n\n**To correct by hand:**\n\n- "+xp.Inline(story+":")) {
		t.Errorf("xp show --only printed\n%s\nwant also what to correct", shown)
	}
}

func TestOnlyTheSectionsNamedGoToAProgramWithWhatNamesTheRecordAndItsVersion(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	changeBody(t, recordPath("feature-a/stories/S001.md"), wholeText)
	changeBody(t, recordPath("feature-a/iterations/01.md"), "## Goal\n\nSpeed.\n\n## Review\n\nReviewed.\n")
	version := decode(t, mustRun(t, checkout, "show", "--output", "json", "1"))["version"]

	for _, format := range []string{"json", "yaml"} {
		for _, run := range []struct {
			args []string
			want map[string]any
		}{
			{[]string{"show", "--only", "result,context", "--output", format, "1"}, map[string]any{
				"type": "story", "number": float64(1), "title": "Story one", "version": version, "result": "It is fast.",
				"other_sections": []any{map[string]any{"heading": "Context", "text": "It was slow.\n\n### Since when\n\nThe first\trelease."}},
			}},
			{[]string{"show", "iteration", "--only", "goal", "--output", format, "1"}, map[string]any{
				"type": "iteration", "number": float64(1), "title": "First",
				"other_sections": []any{map[string]any{"heading": "Goal", "text": "Speed."}},
			}},
		} {
			if got := decodeOutput(t, format, mustRun(t, checkout, run.args...)); !reflect.DeepEqual(got, run.want) {
				t.Errorf("xp %q answered %v, want %v", run.args, got, run.want)
			}
		}
	}
}

func TestShowTextIsRefusedSayingWhatToType(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, args := range [][]string{{"show", "text", "1"}, {"show", "text", "--path", "iteration", "1"}, {"show", "--output", "json", "text", "1"}} {
		stdout, stderr, status := runXP(t, checkout, args...)

		want := `xp show: there is no "show text": "xp show [story|spike|bug|iteration] <number>" prints all the text, and --only the sections that it names` + "\n"
		if stdout != "" || stderr != want || status != 2 {
			t.Errorf("xp %q: printed %q, error output %q, exit status %d; want nothing, %q and 2", args, stdout, stderr, status, want)
		}
	}
}
