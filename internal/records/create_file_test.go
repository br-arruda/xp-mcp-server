package records_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAFileThatAPersonWroteForANewItemGetsWhatXPWrites(t *testing.T) {
	for given, want := range map[string]string{
		"---\ntitle: 'a' # so\n---\n\n## Acceptance criteria\n\nb\n\n## Notes\n": "---\ntitle: 'a' # so\nstatus: pending\ncreated_at: " + createdAt + "\nupdated_at: " + createdAt +
			"\n---\n\n## Acceptance criteria\n\nb\n\n## Notes\n",
		"---\ntitle: a\ntags:\n  - Docs\n  - cli\n  - docs\n---\n\n## Acceptance criteria\n\nb\n": "---\ntitle: a\ntags: [docs, cli]\nstatus: pending\ncreated_at: " + createdAt +
			"\nupdated_at: " + createdAt + "\n---\n\n## Acceptance criteria\n\nb\n",
		// A copy of another item has the dates of that one.
		"---\ntitle: a\nstatus: pending\ncreated_at: 2026-01-31\nupdated_at: yesterday\n---\n\n## Acceptance criteria\n\nb\n": "---\ntitle: a\nstatus: pending\ncreated_at: " +
			createdAt + "\nupdated_at: " + createdAt + "\n---\n\n## Acceptance criteria\n\nb\n",
	} {
		content, problems := read(t, sampleTree()).NewItemFile("sample/it06/S075.md", []byte(given), createdAt)

		if string(content) != want || len(problems) > 0 {
			t.Errorf("NewItemFile() = %s\n%v\nwant %s", content, problems, want)
		}
	}
}

func TestWhatIsWrongInTheFileOfANewItemIsToldWithTheLineItHasThere(t *testing.T) {
	for given, want := range map[string]string{
		"# A story\n":  "sample/it06/S075.md:1: the file must start with a line ---, followed by its fields and by another line ---",
		"---\n---\n\n": `sample/it06/S075.md: the field "title" is missing; write its value`,
		"---\ntitle: a\npoints: 4\n---\n\n## Acceptance criteria\n\nb\n": `sample/it06/S075.md:3: the field "points" is "4"; write 1, 2, 3, 5, 8, 13 or 21`,
		"---\ntitle: a\n---\n\n## Acceptance criteria\n":                 `sample/it06/S075.md:5: the section "## Acceptance criteria" is empty; write its heading and, below it, its text`,
	} {
		_, problems := read(t, sampleTree()).NewItemFile("sample/it06/S075.md", []byte(given), createdAt)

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
