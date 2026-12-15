package core_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAnEmptyLabelOrTitleIsRefusedNamingTheField(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})

	for name, refused := range map[string]struct {
		create func() error
		want   string
	}{
		"iteration without label": {
			create: func() error { _, err := workspace.CreateIteration(core.NewIteration{Title: "Second"}); return err },
			want:   `iteration field "label" is empty`,
		},
		"iteration without title": {
			create: func() error { _, err := workspace.CreateIteration(core.NewIteration{Label: "2"}); return err },
			want:   `iteration field "title" is empty`,
		},
		"story without label": {
			create: func() error {
				_, err := workspace.CreateStory(core.NewItem{Iteration: "1", Title: "Only", Document: criteria()})
				return err
			},
			want: `story field "label" is empty`,
		},
		"story without title": {
			create: func() error {
				_, err := workspace.CreateStory(core.NewItem{Iteration: "1", Label: "1", Document: criteria()})
				return err
			},
			want: `story field "title" is empty`,
		},
	} {
		if err := refused.create(); err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("%s: error = %v, want one containing %q", name, err, refused.want)
		}
	}

	database := databaseOf(home, "feature-a")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 1 {
		t.Errorf("stored iterations = %+v, want only the first", stored)
	}
	if stored := storedRecords(t, database, "story"); len(stored) != 0 {
		t.Errorf("stored stories = %+v, want none", stored)
	}
}

func TestALabelThatIsAWordOfTheCommandLineIsRefusedForEveryKindOfRecordListingTheWords(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	create := map[string]func(label string) error{
		"project": func(label string) error { return errorOf(workspace.CreateProject(label)) },
		"iteration": func(label string) error {
			return errorOf(workspace.CreateIteration(core.NewIteration{Project: "feature-a", Label: label, Title: "Reserved"}))
		},
		"story": func(label string) error {
			return errorOf(workspace.CreateStory(core.NewItem{Project: "feature-a", Iteration: "1", Label: label, Title: "Reserved", Document: criteria()}))
		},
		"spike": func(label string) error {
			return errorOf(workspace.CreateSpike(core.NewItem{Project: "feature-a", Iteration: "1", Label: label, Title: "Reserved", Document: timeBoxed()}))
		},
	}
	words := "mcp, backlog, list, show, create, edit, move, status, close, delete, recover, install, " +
		"project, projects, iteration, iterations, item, items, story, stories, spike, spikes, text, settings, language, skill, " +
		"pending, in_progress, done, discarded, deleted, open, closed, " +
		"project_document, decisions, contracts, item_texts"

	for recordType, create := range create {
		for _, word := range []string{"show", "story", "stories", "settings", "language", "in_progress", "closed", "item_texts"} {
			err := create(word)
			want := fmt.Sprintf("the %s label %q is a word of the command line; a label cannot be any of: %s", recordType, word, words)
			if err == nil || err.Error() != want {
				t.Errorf("creating a %s labeled %q: error = %v, want %q", recordType, word, err, want)
			}
		}
	}

	database := databaseOf(home, "feature-a")
	for recordType, want := range map[string]int{"project": 1, "iteration": 1, "story": 0, "spike": 0} {
		if stored := storedRecords(t, database, recordType); len(stored) != want {
			t.Errorf("stored %s records = %+v, want %d", recordType, stored, want)
		}
	}
	if _, err := os.Stat(databaseOf(home, "show")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the database of a project labeled show: %v, want none", err)
	}
}

func TestALabelNearAWordOfTheCommandLineIsAnOrdinaryLabel(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "settings-2")
	createIteration(t, workspace, core.NewIteration{Label: "Iteration", Title: "First"})

	createStory(t, workspace, core.NewItem{Iteration: "Iteration", Label: "Story", Title: "Capitalized", Document: criteria()})
	createSpike(t, workspace, core.NewItem{Iteration: "Iteration", Label: "done-1", Title: "Suffixed", Document: timeBoxed()})
}

func TestARecordAnEarlierBuildLabeledWithAWordOfTheCommandLineIsStillReadByItsLabel(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Old story", Document: criteria()})
	if err := execBypassingTheProduct(t, databaseOf(home, "feature-a"), `UPDATE records SET label = 'story' WHERE type = 'story'`); err != nil {
		t.Fatal(err)
	}

	if item := readItem(t, workspace, "story"); item.Title != "Old story" {
		t.Errorf("the story labeled story = %+v, want the old story", item)
	}
}
