package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const deletedStory = `---
status: deleted
iteration: 6
priority: low
status_before_deletion: in_progress
deleted_at: 2026-12-03T10:00:00.000Z
---
# Retry an upload that was cut

## Acceptance criteria

- It continues from the last part.
`

func TestADeletedItemKeepsTheStatusItHadAndWhenItWasDeleted(t *testing.T) {
	tree := sampleTree()
	tree[storyPath].Data = []byte(deletedStory)

	item := readWithoutProblems(t, tree).Iterations[0].Items[0]

	if item.Status != "deleted" || item.StatusBeforeDeletion != "in_progress" || item.DeletedAt != "2026-12-03T10:00:00.000Z" {
		t.Errorf("item = %+v, want it deleted with what brings it back", item)
	}
}

func TestADeletedItemWithoutWhatBringsItBackIsAProblem(t *testing.T) {
	for field, says := range map[string]string{
		"status_before_deletion: in_progress\n":  `"status_before_deletion" is missing`,
		"deleted_at: 2026-12-03T10:00:00.000Z\n": `"deleted_at" is missing`,
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(strings.Replace(deletedStory, field, "", 1))

		problems := read(t, tree).Problems

		if len(problems) != 1 || !strings.Contains(problems[0].Text, says) {
			t.Errorf("problems without %q = %v, want one with %q", field, problems, says)
		}
	}
	changed, err := read(t, sampleTree()).Change(storyPath, []byte(deletedStory), records.SetField("status_before_deletion", "deleted"))
	if err == nil || !strings.Contains(err.Error(), "pending, in_progress, done or discarded") {
		t.Errorf("Change() = %s, %v, want the status before refused", changed, err)
	}
}
