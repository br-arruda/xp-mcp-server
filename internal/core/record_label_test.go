package core_test

import (
	"path/filepath"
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
				_, err := workspace.CreateStory(core.NewStory{Iteration: "1", Title: "Only", Document: criteria()})
				return err
			},
			want: `story field "label" is empty`,
		},
		"story without title": {
			create: func() error {
				_, err := workspace.CreateStory(core.NewStory{Iteration: "1", Label: "1", Document: criteria()})
				return err
			},
			want: `story field "title" is empty`,
		},
	} {
		if err := refused.create(); err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("%s: error = %v, want one containing %q", name, err, refused.want)
		}
	}

	database := filepath.Join(home, ".local", "share", "xp", "acme", "sample", "feature-a", "xp.db")
	if stored := storedRecords(t, database, "iteration"); len(stored) != 1 {
		t.Errorf("stored iterations = %+v, want only the first", stored)
	}
	if stored := storedRecords(t, database, "story"); len(stored) != 0 {
		t.Errorf("stored stories = %+v, want none", stored)
	}
}
