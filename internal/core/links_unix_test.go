//go:build unix

package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestNoChangeOfAnItemWritesOverTheLinkThatItsFileIs(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "One")
	createStory(t, workspace, "1", "Two")
	const story = "sample/it01/S002.md"
	text := files(t)["acme/repo/"+story]
	mine := filepath.Join(t.TempDir(), "mine.md")
	if err := errors.Join(os.WriteFile(mine, []byte(text), 0o600), os.Remove(pathOf(story)), os.Symlink(mine, pathOf(story))); err != nil {
		t.Fatal(err)
	}
	read := readItem(t, workspace, "2")
	name := core.ItemName{Number: "2"}
	textRead := readText(t, workspace, name).Version
	for way, change := range map[string]func() error{
		"a field": func() error {
			return errorOf(workspace.ChangeItem(core.ItemChange{Number: "2", Version: read.Version, Fields: map[string]any{"points": 3}}))
		},
		"the text": func() error {
			return errorOf(workspace.ChangeText(core.TextChange{Number: "2", Text: "## Acceptance criteria\n\n- It is another.\n", Version: textRead}))
		},
		"the status": func() error {
			return errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "2", Version: read.Version, Status: "in_progress", By: "agent 7"}))
		},
		"a discard": func() error {
			return errorOf(workspace.ChangeItemStatus(core.StatusChange{Number: "2", Version: read.Version, Status: "discarded", Reason: "Not needed."}))
		},
		"the file": func() error {
			return errorOf(workspace.ChangeItemFile(core.FileChange{Number: "2", Read: text, Content: strings.Replace(text, "Two", "Other", 1)}))
		},
		"a move": func() error {
			return errorOf(workspace.MoveItem(core.ItemMove{Number: "2", Version: read.Version, Iteration: "2"}))
		},
		"a deletion": func() error { return errorOf(workspace.DeleteItem(name)) },
	} {
		t.Run(way, func(t *testing.T) {
			err := change()

			checkRefused(t, way, err, pathOf(story)+" is a link, which xp does not write over, so nothing was changed")
			if leadsTo, err := os.Readlink(pathOf(story)); leadsTo != mine {
				t.Errorf("the link leads to %q (%v), want it as it was", leadsTo, err)
			}
			if content, err := os.ReadFile(mine); string(content) != text {
				t.Errorf("where the link leads has %q (%v), want it as it was", content, err)
			}
			if entry := gittest.Git(t, repository(), "ls-files", "--stage", "acme/repo/"+story); !strings.HasPrefix(entry, "120000 ") {
				t.Errorf("git has %q, want the link", entry)
			}
			if status := gittest.Git(t, repository(), "status", "--porcelain"); status != "" {
				t.Errorf("git status = %q, want all committed", status)
			}
		})
	}
}
