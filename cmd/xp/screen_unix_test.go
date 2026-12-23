//go:build unix

package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// Only where the terminal passes on what xp wrote is there something to compare the screen with: a console sends its
// own painting of it.
func TestTheScreenShowsOfARunOfXPTheLinesThatXPWrote(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	t.Setenv("NO_COLOR", "")
	withNoSpaceAtTheEnd := regexp.MustCompile(`(?m) +$`)
	for _, kind := range []string{"dumb", "xterm-256color"} {
		t.Setenv("TERM", kind)

		at := startAtATerminal(t, checkout, "show 1", columnsOfATest, rowsOfATest, false, nil)
		status := at.ends(limitAtATerminal)

		// A space with a background is seen, so the screen keeps it where it ends a line.
		lines := func(text string) string { return withNoSpaceAtTheEnd.ReplaceAllString(ansi.Strip(text), "") }
		wrote := lines(strings.ReplaceAll(at.sent.String(), "\r\n", "\n"))
		if shown := at.screen.text(); lines(shown) != wrote || status != 0 || !strings.Contains(wrote, "Story one") || strings.Contains(shown, "\x1b[") != (kind != "dumb") {
			t.Errorf("with TERM=%s the screen shows %q, exit status %d; want the lines that xp wrote, %q, with its style only where it has one", kind, shown, status, wrote)
		}
	}
}
