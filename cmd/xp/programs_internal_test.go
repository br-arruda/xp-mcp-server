package main

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

func TestTheQuestionAboutAPathTellsOfTheEntryOfThePATHOnlyWhenItIsNotAWholePath(t *testing.T) {
	for name, test := range map[string]struct {
		found program.Finding
		want  string
	}{
		"a whole path": {
			program.Finding{Name: "git", Found: "/usr/bin/git"},
			"git [/usr/bin/git]: ",
		},
		"a relative entry": {
			program.Finding{Name: "git", Found: "/code/bin/git", Through: `through the entry "bin" of the PATH`},
			"git was found through the entry \"bin\" of the PATH.\ngit [/code/bin/git]: ",
		},
		"an empty entry": {
			program.Finding{Name: "git", Found: "/code/git", Through: "through an empty entry of the PATH"},
			"git was found through an empty entry of the PATH.\ngit [/code/git]: ",
		},
		"not found": {
			program.Finding{Name: "pre-commit"},
			"pre-commit [not found; Enter goes on without it]: ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := pathQuestion(test.found); got != test.want {
				t.Errorf("pathQuestion() = %q, want %q", got, test.want)
			}
		})
	}
}
