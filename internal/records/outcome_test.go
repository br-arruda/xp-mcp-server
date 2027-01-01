package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheDecisionsAndTheResultOfAnItemAreReadAndNoneOfThemIsNeeded(t *testing.T) {
	const told = "\n## Decisions\n\n- Files, because an editor opens them.\n\n## Result\n\nIt is kept.\n"
	for _, c := range []struct{ name, path, content, decisions, result string }{
		{"a story with both", storyPath, storyFile + told, "- Files, because an editor opens them.", "It is kept."},
		{"a spike with both", spikePath, spikeFile + told, "- Files, because an editor opens them.", "It is kept."},
		{"a story with no decision", storyPath, strings.Replace(storyFile, "origin:", "decisions: none\norigin:", 1), "none", ""},
		{"a done story of before", storyPath, strings.Replace(storyFile, "status: in_progress", "status: done\nclosed_at: 2026-12-14", 1), "", ""},
		{"a done story with a result added twice before", storyPath, strings.Replace(storyFile, "status: in_progress", "status: done\nclosed_at: 2026-12-14", 1) + told + "\n## Result\n\nAnd more.\n",
			"- Files, because an editor opens them.", "It is kept."},
		{"a discarded spike", spikePath, strings.Replace(spikeFile, "status: done", "status: discarded\ndiscard_reason: a", 1), "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			tree := sampleTree()
			tree[c.path].Data = []byte(c.content)

			for _, item := range readWithoutProblems(t, tree).Iterations[0].Items {
				if item.Path == c.path && (item.Decisions != c.decisions || item.Result != c.result) {
					t.Errorf("decisions = %q and result %q, want %q and %q", item.Decisions, item.Result, c.decisions, c.result)
				}
			}
		})
	}
}

func TestASectionThatMayBeAbsentIsTakenOutWithItsHeadingWhenItHasNoText(t *testing.T) {
	const decisions, result = "\n## Decisions\n\n- One.\n", "\n## Result\n\nTwo.\n"
	for _, section := range []struct{ name, before, after string }{
		{"decisions", storyFile + decisions + result, storyFile + result},
		{"result", storyFile + decisions + result, storyFile + decisions},
		{"result", storyFile + decisions, storyFile + decisions},
	} {
		if got := change(t, storyPath, section.before, records.SetSection(section.name, "")); got != section.after {
			t.Errorf("without %s =\n%s\nwant\n%s", section.name, got, section.after)
		}
	}
}
