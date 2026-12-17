package main_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const wholeText = "Before any heading.\n\n## Context\n\nIt was slow.\n\n### Since when\n\nThe first\trelease.\n\n" +
	"## Result\n\nIt is fast.\n\n## Acceptance criteria\n\nIt works.\n\n## Notes, by hand\n\n- One.\n"

func TestShowPrintsWhatARecordIsAndThenAllItsTextInTheOrderOfTheFile(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story, iteration := recordPath("feature-a/it01/S001.md"), recordPath("feature-a/it01/iteration.md")
	changeBody(t, story, wholeText)
	changeBody(t, iteration, "## Review\n\nReviewed\tup to 1a2b3c4.\n")

	shown := mustRun(t, checkout, "show", "1")
	edited := mustRun(t, checkout, "edit", "--points", "2", "1")
	shownIteration := mustRun(t, checkout, "show", "iteration", "1")

	want := "Story 1: Story one\nIteration: 1\nStatus: pending\nPoints: 2\nFile: " + story + "\n\n" + wholeText
	if shown != want || edited != want {
		t.Errorf("xp show 1 printed\n%s\nand xp edit\n%s\nwant both\n%s", shown, edited, want)
	}
	if want := "\n1       story  normal    ready   2         Story one\n\n"; !strings.HasPrefix(shownIteration, "Iteration 1: First\nStatus: open\n") ||
		!strings.Contains(shownIteration, want) || !strings.HasSuffix(shownIteration, "\n\n## Review\n\nReviewed\tup to 1a2b3c4.\n") {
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
	changeBody(t, recordPath("feature-a/it01/S001.md"), wholeText)
	changeBody(t, recordPath("feature-a/it01/iteration.md"), "## Review\n\nReviewed.\n")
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
