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

func TestTheDataForAProgramShowsWhatATerminalWouldObeyOnlyWhenItIsPrintedAtOne(t *testing.T) {
	checkout := projectWithHostileTexts(t)
	t.Setenv("TERM", "xterm-256color")
	setField(t, recordPath("feature-a/it01/S001.md"), "title", `"Story \e\x7f\u009b\u202eone"`)

	for format, title := range map[string]struct{ piped, seen string }{
		"json": {"Story \\u001b\x7f\u009b\u202eone", "Story \\u001b␡<U+009B><U+202E>one"},
		"yaml": {"Story \\e\\x7F\\x9B\u202eone", "Story \\e\\x7F\\x9B<U+202E>one"},
		"csv":  {"Story \x1b\x7f\u009b\u202eone", "Story ␛␡<U+009B><U+202E>one"},
		"tsv":  {"Story \x1b\x7f\u009b\u202eone", "Story ␛␡<U+009B><U+202E>one"},
	} {
		args := []string{"list", "items", "--output", format}
		piped := mustRun(t, checkout, args...)
		seen, status := atATerminal(t, checkout, "", strings.Join(args, " "))

		if !strings.Contains(piped, title.piped) {
			t.Errorf("xp %v in a pipe printed %q, want %q", args, piped, title.piped)
		}
		if want := asAtATerminal(strings.Replace(piped, title.piped, title.seen, 1)); seen != want || status != 0 {
			t.Errorf("xp %v at a terminal printed %q, exit status %d; want %q and 0", args, seen, status, want)
		}
	}
}

func TestTheStyleIsOnlyAtATerminalOfAPersonWhoWantsColors(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	plain := mustRun(t, checkout, "backlog")

	dressed, status := atATerminal(t, checkout, "", "backlog")
	if status != 0 || !strings.Contains(dressed, "\x1b[1mTITLE") || !strings.Contains(dressed, "│") || strings.Contains(dressed, "| TITLE") {
		t.Errorf("xp backlog at a terminal printed %q, exit status %d; want its style", dressed, status)
	}
	if strings.Contains(dressed, "\x1b]11;?") || strings.Contains(dressed, "\x1b[c") {
		t.Errorf("xp backlog at a terminal printed %q, want it to ask the terminal nothing", dressed)
	}
	for name, value := range map[string]string{"NO_COLOR": "1", "TERM": "dumb"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if seen, _ := atATerminal(t, checkout, "", "backlog"); seen != asAtATerminal(plain) {
				t.Errorf("with %s=%s xp backlog at a terminal printed\n%s\nwant it as in a pipe\n%s", name, value, seen, plain)
			}
		})
	}
	if !strings.HasPrefix(plain, "# Project feature-a\n") {
		t.Errorf("xp backlog in a pipe printed %q, want the markdown", plain)
	}
}
