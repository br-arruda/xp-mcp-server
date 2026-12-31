package records_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAFileThatAPersonWroteForANewItemGetsWhatXPWrites(t *testing.T) {
	for given, want := range map[string]string{
		"---\norigin: 'a' # so\n---\n# a\n\n## Acceptance criteria\n\nb\n\n## Notes\n": "---\norigin: 'a' # so\nstatus: pending\ncreated_at: " + createdAt + "\nupdated_at: " + createdAt +
			"\n---\n# a\n\n## Acceptance criteria\n\nb\n\n## Notes\n",
		"---\ntags:\n  - Docs\n  - cli\n  - docs\n---\n# a\n\n## Acceptance criteria\n\nb\n": "---\ntags: [docs, cli]\nstatus: pending\ncreated_at: " + createdAt +
			"\nupdated_at: " + createdAt + "\n---\n# a\n\n## Acceptance criteria\n\nb\n",
		// A copy of another item has the dates of that one.
		"---\nstatus: pending\ncreated_at: 2026-01-31\nupdated_at: yesterday\n---\n# a\n\n## Acceptance criteria\n\nb\n": "---\nstatus: pending\ncreated_at: " +
			createdAt + "\nupdated_at: " + createdAt + "\n---\n# a\n\n## Acceptance criteria\n\nb\n",
	} {
		content, problems := read(t, sampleTree()).NewItemFile("sample/stories/S075.md", 0, []byte(given), createdAt)

		if string(content) != want || len(problems) > 0 {
			t.Errorf("NewItemFile() = %s\n%v\nwant %s", content, problems, want)
		}
	}
}

func TestWhatIsWrongInTheFileOfANewItemIsToldWithTheLineItHasThere(t *testing.T) {
	for given, want := range map[string]string{
		"# A story\n":  "sample/stories/S075.md:1: the file must start with a line ---, followed by its fields and by another line ---",
		"---\n---\n\n": "sample/stories/S075.md: the story has no title; write it in the first line below the fields, after a # and a space, such as # A title",
		"---\npoints: 4\n---\n# a\n\n## Acceptance criteria\n\nb\n": `sample/stories/S075.md:2: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`,
		"---\niteration: 6\n---\n# a\n\n## Acceptance criteria\n":   `sample/stories/S075.md:6: the section "## Acceptance criteria" is empty; write its heading and, below it, its text`,
	} {
		_, problems := read(t, sampleTree()).NewItemFile("sample/stories/S075.md", 0, []byte(given), createdAt)

		if len(problems) == 0 || problems[0].Error() != want {
			t.Errorf("NewItemFile(%q) has the problems %v, want %q first", given, problems, want)
		}
	}
}

func TestTheNameThatAPersonGaveToAFileMayHaveANumber(t *testing.T) {
	for name, want := range map[string]int{"S010.md": 10, "S12-sign-in.md": 12, "K7": 7, "K007": 7, "B7.md": 7, "b010.md": 10, "sign-in.md": 0, "2nd.md": 0} {
		if number := records.NumberInName(name); number != want {
			t.Errorf("NumberInName(%q) = %d, want %d", name, number, want)
		}
	}
}
