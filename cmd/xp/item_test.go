package main

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAnItemIsPrintedWholeWithItsFieldsAndThenItsSections(t *testing.T) {
	inZone(t, -3)
	for name, printed := range map[string]struct {
		item core.Item
		want string
	}{
		"a discarded story": {core.Item{
			Type: "story", Number: 7, Iteration: 2, Title: "Command line", Status: "discarded",
			StartedAt: "2026-12-14T10:00:00.000Z", StartedBy: "agent 7", ClosedAt: "2026-12-14T11:00:00.000Z",
			Points: 3, Theme: "CLI", Origin: "review", DiscardReason: "Replaced by 8", Path: "/S007.md",
			Sections: []core.Section{{Heading: "Acceptance criteria", Text: "- It shows.\n- It edits."}},
		}, `# Story 7: Command line

- **Iteration:** 2
- **Status:** discarded
- **Started:** 2026-12-14 07:00 by agent 7
- **Closed:** 2026-12-14 08:00
- **Points:** 3
- **Theme:** CLI
- **Origin:** review
- **Discard reason:** Replaced by 8
- **File:** /S007.md

## Acceptance criteria

- It shows.
- It edits.
`},
		"a deleted story with a date written by hand": {core.Item{
			Type: "story", Number: 7, Iteration: 2, Title: "Gone", Status: "deleted", StatusBeforeDeletion: "done",
			ClosedAt: "2026-12-16", DeletedAt: "2026-12-17T01:32:10.000Z", Path: "/S007.md",
		}, `# Story 7: Gone

- **Iteration:** 2
- **Status:** deleted
- **Closed:** 2026-12-16
- **Deleted:** 2026-12-16 22:32, was done
- **File:** /S007.md
`},
		"a story in progress": {core.Item{
			Type: "story", Number: 8, Iteration: 2, Title: "Taken", Status: "in_progress", Path: "/S008.md",
			StartedAt: "2026-12-17T01:32:10.000Z", StartedOn: "desk", StartedBy: "agent 7",
		}, `# Story 8: Taken

- **Iteration:** 2
- **Status:** in_progress
- **Started:** on desk, by "agent 7", since 2026-12-16 22:32
- **File:** /S008.md
`},
		"a story that a person put in progress by hand": {core.Item{
			Type: "story", Number: 9, Iteration: 2, Title: "By hand", Status: "in_progress", Path: "/S009.md",
		}, `# Story 9: By hand

- **Iteration:** 2
- **Status:** in_progress
- **Started:** nobody is known to have it
- **File:** /S009.md
`},
		"a concluded spike": {core.Item{
			Type: "spike", Number: 2, Iteration: 1, Title: "Worktrees", Status: "done",
			StartedAt: "2026-12-14T10:00:00.000Z", ClosedAt: "2026-12-14T11:00:00.000Z",
			TimeBox: "2h", Path: "/K002/README.md",
			Sections: []core.Section{{Heading: "Uncertainties", Text: "Does it work?"}, {Heading: "Findings", Text: "It works."},
				{Heading: "Decisions", Text: "none"}, {Heading: "Result", Text: "It is kept."}},
		}, `# Spike 2: Worktrees

- **Iteration:** 1
- **Status:** done
- **Started:** 2026-12-14 07:00
- **Closed:** 2026-12-14 08:00
- **Time box:** 2h
- **File:** /K002/README.md

## Uncertainties

Does it work?

## Findings

It works.

## Decisions

none

## Result

It is kept.
`},
		"a spike with code beside its report": {core.Item{
			Type: "spike", Number: 3, Iteration: 1, Title: "Beside", Status: "pending", TimeBox: "2h", Path: "/K003/README.md",
			Code: &core.SpikeCode{Folder: "/K003", Open: "cd /K003"},
		}, `# Spike 3: Beside

- **Iteration:** 1
- **Status:** pending
- **Time box:** 2h
- **File:** /K003/README.md
- **Code:** /K003

To open it:

` + "```\ncd /K003\n```\n"},
		"a spike with code in a branch": {core.Item{
			Type: "spike", Number: 3, Iteration: 1, Title: "Branch", Status: "pending", TimeBox: "2h", Path: "/K003/README.md",
			Code: &core.SpikeCode{Folder: "spikes/K003", Branch: "spike/probe", Commit: "1a2b3c4", Open: "git"},
		}, `# Spike 3: Branch

- **Iteration:** 1
- **Status:** pending
- **Time box:** 2h
- **File:** /K003/README.md
- **Code:** spikes/K003 in the commit 1a2b3c4 of the branch spike/probe

To open it:

` + "```\ngit\n```\n"},
		"a spike with code in a branch and no folder": {core.Item{
			Type: "spike", Number: 3, Iteration: 1, Title: "Branch", Status: "pending", TimeBox: "2h", Path: "/K003/README.md",
			Code: &core.SpikeCode{Branch: "spike/probe", Commit: "1a2b3c4", Open: "git"},
		}, `# Spike 3: Branch

- **Iteration:** 1
- **Status:** pending
- **Time box:** 2h
- **File:** /K003/README.md
- **Code:** in the commit 1a2b3c4 of the branch spike/probe

To open it:

` + "```\ngit\n```\n"},
		"a pending story whose file has problems": {core.Item{
			Type: "story", Number: 1, Iteration: 1, Title: "Story one", Status: "pending", Path: "/S001.md",
			Problems: []string{"/S001.md:3: one", "/S001.md:4: other"},
		}, `# Story 1: Story one

- **Iteration:** 1
- **Status:** pending
- **File:** /S001.md

**To correct by hand:**

- /S001.md:3: one
- /S001.md:4: other
`},
	} {
		var out strings.Builder
		if err := writeItem(&out, printed.item); err != nil || out.String() != printed.want {
			t.Errorf("writeItem() of %s printed\n%s(%v)\nwant\n%s", name, out.String(), err, printed.want)
		}
	}
}
