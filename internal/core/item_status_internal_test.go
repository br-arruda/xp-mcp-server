package core

import (
	"strings"
	"testing"
)

func TestWhichStatusChangesOfAStoryAreAllowed(t *testing.T) {
	pending := Item{Type: "story", Label: "3", Status: "pending", CreatedAt: "2026-01-01", UpdatedAt: "2026-01-02"}
	inProgress := Item{Type: "story", Label: "3", Status: "in_progress", UpdatedAt: "2026-01-03", StartedAt: "2026-01-03"}
	taken := Item{Type: "story", Label: "3", Status: "in_progress", UpdatedAt: "2026-01-03", StartedAt: "2026-01-03", StartedBy: "agent 7"}
	done := Item{Type: "story", Label: "3", Status: "done", UpdatedAt: "2026-01-04", ClosedAt: "2026-01-04"}
	discarded := Item{Type: "story", Label: "3", Status: "discarded", UpdatedAt: "2026-01-05", ClosedAt: "2026-01-05"}
	spike := Item{Type: "spike", Label: "S1", Status: "in_progress", UpdatedAt: "2026-01-03", StartedAt: "2026-01-03"}
	for name, change := range map[string]struct {
		story     Item
		to        string
		reason    string
		discovery string
		read      string
		want      []string
	}{
		"pending to in_progress":               {story: pending, to: "in_progress"},
		"in_progress back to pending":          {story: inProgress, to: "pending"},
		"pending to done":                      {story: pending, to: "done"},
		"in_progress to done":                  {story: inProgress, to: "done"},
		"pending to discarded with a reason":   {story: pending, to: "discarded", reason: "Obsolete"},
		"in_progress to discarded with reason": {story: inProgress, to: "discarded", reason: "Obsolete"},
		"to discarded without a reason": {
			story: inProgress, to: "discarded", want: []string{`"reason"`},
		},
		"a reason to start": {
			story: pending, to: "in_progress", reason: "Urgent", want: []string{`the argument "reason" applies only to a discard`},
		},
		"a reason to return to pending": {
			story: inProgress, to: "pending", reason: "Blocked", want: []string{`the argument "reason" applies only to a discard`},
		},
		"a reason to finish": {
			story: inProgress, to: "done", reason: "Shipped", want: []string{`the argument "reason" applies only to a discard`},
		},
		"an unknown status": {
			story: pending, to: "closed",
			want: []string{`"closed"`, `"pending", "in_progress", "done", "discarded"`},
		},
		"a done story": {
			story: done, to: "pending", want: []string{`story "3" is done since 2026-01-04`, "never changes again"},
		},
		"a discarded story": {
			story: discarded, to: "discarded", reason: "Again",
			want: []string{`story "3" is discarded since 2026-01-05`, "never changes again"},
		},
		"the status the story already has, in progress": {
			story: inProgress, to: "in_progress", want: []string{`story "3" is already in_progress since 2026-01-03`},
		},
		"the status the story already has, in progress, with who started it": {
			story: taken, to: "in_progress", want: []string{`story "3" is already in_progress since 2026-01-03 by "agent 7"`},
		},
		"a spike concluded with its discovery": {story: spike, to: "done", discovery: "It works."},
		"a spike concluded without its discovery": {
			story: spike, to: "done", want: []string{`concluding a spike needs the argument "discovery"`},
		},
		"a spike discarded with a reason and no discovery": {story: spike, to: "discarded", reason: "Obsolete"},
		"a discovery for a story": {
			story: inProgress, to: "done", discovery: "It works.",
			want: []string{`the argument "discovery" applies only to concluding a spike`},
		},
		"a discovery to discard a spike": {
			story: spike, to: "discarded", reason: "Obsolete", discovery: "It works.",
			want: []string{`the argument "discovery" applies only to concluding a spike`},
		},
		"a discovery to return a spike to pending": {
			story: spike, to: "pending", discovery: "It works.",
			want: []string{`the argument "discovery" applies only to concluding a spike`},
		},
		"a stale version": {
			story: at(pending, "b"), to: "in_progress", read: "a",
			want: []string{`story "3" changed since version a was read`, `"version":"b"`},
		},
		"a done story read at a stale version": {
			story: at(done, "b"), to: "pending", read: "a", want: []string{`story "3" is done since 2026-01-04`},
		},
		"the status the story already has, read at a stale version": {
			story: at(taken, "b"), to: "in_progress", read: "a",
			want: []string{`story "3" is already in_progress since 2026-01-03 by "agent 7"`},
		},
		"the status the story already has, pending": {
			story: pending, to: "pending", want: []string{`story "3" is already pending since 2026-01-02`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkStatusChange(change.story, StatusChange{
				Version: change.read, Status: change.to, Reason: change.reason, Discovery: change.discovery,
			})

			if change.want == nil {
				if err != nil {
					t.Errorf("checkStatusChange() error = %v, want the change allowed", err)
				}
				return
			}
			for _, part := range change.want {
				if err == nil || !strings.Contains(err.Error(), part) {
					t.Errorf("checkStatusChange() error = %v, want one containing %q", err, part)
				}
			}
		})
	}
}

func at(item Item, version string) Item {
	item.Version = version
	return item
}
