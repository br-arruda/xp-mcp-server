package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const hostileText = "## Notes\n\nBefore \x1b[31mred\x1b[0m, \u009b33myellow and \u202egpj.exe.\n"

// projectWithHostileTexts has in the story 1 what a terminal would obey, as another host could have written it.
func projectWithHostileTexts(t *testing.T) (checkout string) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout = gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	setField(t, recordPath("feature-a/it01/S001.md"), "title", `"Story \e]0;taken\a\u009bone"`)
	changeBody(t, recordPath("feature-a/it01/S001.md"), hostileText+storyText)
	return checkout
}

func TestWhatATerminalWouldObeyIsShownAndNotPassedOnAlsoInAPipe(t *testing.T) {
	checkout := projectWithHostileTexts(t)
	obeyed := regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f\x{80}-\x{9f}\x{202a}-\x{202e}]`)

	for _, args := range [][]string{{"show", "1"}, {"backlog"}, {"list", "items"}, {"show", "iteration", "1"}, {"list", "items", "--only", "notes"}} {
		printed := mustRun(t, checkout, args...)
		if found := obeyed.FindString(printed); found != "" {
			t.Errorf("xp %v printed %q, want no %q in it", args, printed, found)
		}
		if !strings.Contains(printed, "Story ␛]0;taken␇<U+009B>one") {
			t.Errorf("xp %v printed %q, want the characters of the title shown", args, printed)
		}
	}
	for _, format := range []string{"json", "yaml"} {
		printed := mustRun(t, checkout, "show", "--output", format, "1")
		if strings.ContainsAny(printed, "\x1b\a") {
			t.Errorf("xp show --output %s printed %q, want what starts a command of a terminal escaped", format, printed)
		}
		if title := decodeOutput(t, format, printed)["title"]; title != "Story \x1b]0;taken\a\u009bone" {
			t.Errorf("xp show --output %s has the title %q, want it as it is in the record", format, title)
		}
	}
}
