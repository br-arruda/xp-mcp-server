package main

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAStoryIsPrintedWholeWithItsKnownFieldsFirstAndTheOtherFieldsOfItsDocumentAfter(t *testing.T) {
	story := core.Item{
		Type: "story", Label: "7", Iteration: "2", Title: "Command line", Status: "discarded",
		StartedAt: "2026-12-14T10:00:00.000Z", StartedBy: "agent 7", ClosedAt: "2026-12-14T11:00:00.000Z",
		Document: map[string]any{
			"acceptance_criteria": []any{"It shows.", "It edits."}, "points": float64(3), "theme": "CLI",
			"origin": "review", "discard_reason": "Replaced by 8", "notes": "Keep it small", "size": map[string]any{"lines": float64(40)},
		},
	}
	var out strings.Builder

	if err := writeItem(&out, core.Workspace{}, "", story); err != nil {
		t.Fatal(err)
	}

	want := `Story 7: Command line
Iteration: 2
Status: discarded
Started: 2026-12-14T10:00:00.000Z by agent 7
Closed: 2026-12-14T11:00:00.000Z
Points: 3
Theme: CLI
Origin: review
Acceptance criteria:
  - It shows.
  - It edits.
Discard reason: Replaced by 8
notes: Keep it small
size: {"lines":40}
`
	if out.String() != want {
		t.Errorf("writeItem() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestASpikeIsPrintedWithItsTimeBoxItsUncertaintiesAndItsDiscovery(t *testing.T) {
	spike := core.Item{
		Type: "spike", Label: "S1", Iteration: "1", Title: "Worktrees", Status: "done",
		StartedAt: "2026-12-14T10:00:00.000Z", ClosedAt: "2026-12-14T11:00:00.000Z",
		Document: map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h", "discovery": "It works."},
	}
	var out strings.Builder

	if err := writeItem(&out, core.Workspace{}, "", spike); err != nil {
		t.Fatal(err)
	}

	want := `Spike S1: Worktrees
Iteration: 1
Status: done
Started: 2026-12-14T10:00:00.000Z
Closed: 2026-12-14T11:00:00.000Z
Time box: 2h
Uncertainties:
  - Does it work?
Discovery: It works.
`
	if out.String() != want {
		t.Errorf("writeItem() printed\n%s\nwant\n%s", out.String(), want)
	}
}

func TestAPendingStoryHasNoStartAndNoClosingLine(t *testing.T) {
	story := core.Item{
		Type: "story", Label: "1", Iteration: "1", Title: "Story one", Status: "pending",
		Document: map[string]any{"acceptance_criteria": []any{"It works."}},
	}
	var out strings.Builder

	if err := writeItem(&out, core.Workspace{}, "", story); err != nil {
		t.Fatal(err)
	}

	want := "Story 1: Story one\nIteration: 1\nStatus: pending\nAcceptance criteria:\n  - It works.\n"
	if out.String() != want {
		t.Errorf("writeItem() printed %q, want %q", out.String(), want)
	}
}
