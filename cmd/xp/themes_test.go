package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestNoCommandTakesATheme(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, args := range [][]string{
		{"create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--theme", "CLI", "Story"},
		{"edit", "--theme", "CLI", "1"},
	} {
		if _, stderr, status := runXP(t, checkout, args...); status != 2 || !strings.Contains(stderr, "flag provided but not defined: -theme") {
			t.Errorf("xp %v: error output %q, exit status %d; want the flag refused, and 2", args, stderr, status)
		}
	}
}

func TestTheThemesOfAnEarlierXPAreShownAsTagsAndWrittenSoOnlyWhenAsked(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	projectWithAStory(t, checkout, "website")
	file := recordPath("feature-a/it01/S001.md")
	setField(t, file, "points", "2\ntheme: Access Control")
	mustRun(t, checkout, "create", "iteration", "--project", "feature-a", "Second")
	before := mustRead(t, file)

	shown := mustRun(t, checkout, "show", "--project", "feature-a", "1")
	said := mustRun(t, checkout, "edit", "themes")
	unchanged := mustRead(t, file)
	done := mustRun(t, checkout, "edit", "themes", "--to-tags")

	if !strings.Contains(shown, "- **Tags:** access-control\n") || strings.Contains(shown, "**Theme") {
		t.Errorf("xp show printed %q, want the theme as a tag", shown)
	}
	const table = "\n\n| THEME | TAG | ITEMS |\n| --- | --- | --- |\n| Access Control | access-control | 1 |\n"
	const none = "# Project website\n\nNo item has a theme that can become a tag.\n"
	if said = unpadded(said); !strings.HasPrefix(said, "# Project feature-a\n\nEach theme becomes a tag of its items with `xp edit themes --to-tags`; nothing was changed.") ||
		!strings.Contains(said, table) || !strings.HasSuffix(said, none) || unchanged != before {
		t.Errorf("xp edit themes printed\n%s\nand left\n%s\nwant what would change, and the file as it was", said, unchanged)
	}
	if want := "# Project feature-a\n\nThese themes are now tags of their items." + table + none; unpadded(done) != want {
		t.Errorf("xp edit themes --to-tags printed\n%s\nwant\n%s", unpadded(done), want)
	}
	if written := mustRead(t, file); !strings.Contains(written, "\ntags: [access-control]\n") || strings.Contains(written, "theme") {
		t.Errorf("the file is\n%s\nwant the tag in place of the theme", written)
	}
}

func TestAConversionOfThemesThatWasKilledIsFinishedByTheSameCommand(t *testing.T) {
	for _, at := range []string{"add", "commit --quiet"} {
		t.Run(at, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			projectWithAStory(t, checkout, "feature-a")
			file := recordPath("feature-a/it01/S001.md")
			setField(t, file, "points", "2\ntheme: CLI")
			mustRun(t, checkout, "create", "iteration", "--project", "feature-a", "Second")
			t.Run("killed", func(t *testing.T) {
				gittest.BeforeGit(t, at, standin.KillTheCaller)
				if _, _, status := runBuiltXP(t, checkout, "edit", "themes", "--to-tags"); status == 0 {
					t.Fatal("the command was not killed")
				}
			})
			if written := mustRead(t, file); strings.Contains(written, "theme") {
				t.Fatalf("the command was killed before it wrote\n%s", written)
			}

			mustRun(t, checkout, "edit", "themes", "--to-tags")

			root := filepath.Dir(filepath.Dir(filepath.Dir(recordPath("feature-a"))))
			if left := gittest.Git(t, root, "status", "--porcelain"); left != "" {
				t.Errorf("what is not committed:\n%s\nwant nothing", left)
			}
			if model := gittest.Git(t, root, "show", "HEAD:"+records.ModelFile); !strings.HasPrefix(model, "3\n") {
				t.Errorf("the model committed is %q, want 3", model)
			}
		})
	}
}
