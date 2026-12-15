package main_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestShowSettingsPrintsWhereEachArtifactLivesInATableOrAsTheToolAnswers(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	texts := filepath.Join(filepath.Dir(core.DatabasePath(home, "acme", "sample", "feature-a")), "iterations")

	stdout, stderr, status := runXP(t, checkout, "show", "settings")

	want := "Project feature-a\n\n" +
		"ARTIFACT          STORAGE     PATH             RESOLVED\n" +
		"project_document  repository  docs/project.md  docs/project.md\n" +
		"decisions         repository  docs/decisions/  docs/decisions/\n" +
		"contracts         repository  docs/            docs/\n" +
		"spikes            repository  spikes/          spikes/\n" +
		"item_texts        local       iterations/      " + texts + "\n" +
		"\nLanguage of the records: repository\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("xp show settings: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
	}

	for _, args := range [][]string{
		{"show", "settings", "--output", "json", "--project", "feature-a"},
		{"show", "--output", "json", "settings"},
	} {
		stdout, stderr, status = runXP(t, checkout, args...)

		var answered core.Settings
		if err := json.Unmarshal([]byte(stdout), &answered); err != nil || stderr != "" || status != 0 ||
			answered.Project != "feature-a" || len(answered.Storage) != 5 || answered.Storage[4].Resolved != texts || answered.Language.Mode != "repository" || answered.Version == "" {
			t.Errorf("xp %v: printed %q (%v), error output %q, exit status %d; want the settings as the tool answers them",
				args, stdout, err, stderr, status)
		}
	}
	if stdout, _, _ := runXP(t, checkout, "show", "settings", "--output", "yaml"); !strings.Contains(stdout, "artifact: item_texts\n") {
		t.Errorf("xp show settings --output yaml printed %q, want the settings as YAML", stdout)
	}
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "settings", "Named settings")
	if stdout, stderr, _ := runXP(t, checkout, "show", "story", "settings"); !strings.HasPrefix(stdout, "Story settings: Named settings\n") {
		t.Errorf("xp show story settings printed %q, error output %q; want the story labeled settings", stdout, stderr)
	}
}

func TestEditSettingsChangesOneArtifactReadingTheVersionItselfAndSaysNoFileMoved(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--storage", "repository", "--path", "docs/adr/", "decisions")

	changed := "decisions         repository  docs/adr/        docs/adr/\n"
	moved := "No file was moved: what is at the old destination stays there, and a text of an item already written there " +
		"is still read and written there.\n"
	if !strings.Contains(stdout, changed) || !strings.HasSuffix(stdout, "\n"+moved) || stderr != "" || status != 0 {
		t.Errorf("xp edit settings: printed %q, error output %q, exit status %d; want the settings with %q and then %q",
			stdout, stderr, status, changed, moved)
	}
	if shown, _, _ := runXP(t, checkout, "show", "settings"); !strings.Contains(shown, changed) {
		t.Errorf("xp show settings after the edit printed %q, want %q", shown, changed)
	}
	stdout, stderr, status = runXP(t, checkout, "edit", "--project", "feature-a", "settings", "--storage", "github", "--path", "docs/", "decisions")
	if want := `xp edit: the storage "github" is neither repository nor local` + "\n"; stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit settings with another storage: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
	stdout, stderr, status = runXP(t, checkout, "edit", "settings", "--storage", "repository", "--path", "docs/iterations/", "item_texts")
	if want := "xp edit: the texts of the items are kept only in the local folder of the project, because the server never " +
		"reads or writes files of the repository; give the storage local for item_texts\n"; stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit settings of item_texts in the repository: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
}

func TestEditSettingsChangesTheLanguageOfTheRecordsSayingNothingAboutFiles(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--mode", "fixed", "--language", "Português do Brasil", "language")

	want := "\nLanguage of the records: fixed, Português do Brasil\n"
	if !strings.HasSuffix(stdout, "\n"+want) || strings.Contains(stdout, "No file was moved") || stderr != "" || status != 0 {
		t.Errorf("xp edit settings language: printed %q, error output %q, exit status %d; want the settings ending in %q, "+
			"nothing about files", stdout, stderr, status, want)
	}
	if shown, _, _ := runXP(t, checkout, "show", "settings"); !strings.HasSuffix(shown, want) {
		t.Errorf("xp show settings after the edit printed %q, want it to end in %q", shown, want)
	}
	stdout, _, _ = runXP(t, checkout, "edit", "settings", "--output", "json", "--mode", "user", "language")
	var answered core.Settings
	if err := json.Unmarshal([]byte(stdout), &answered); err != nil || answered.Language != (core.Language{Mode: "user"}) {
		t.Errorf("xp edit settings --output json --mode user language printed %q (%v), want the settings with the mode user", stdout, err)
	}
	stdout, stderr, status = runXP(t, checkout, "edit", "settings", "--mode", "user", "--storage", "local", "--path", "spikes/", "spikes")
	if want := "xp edit: give either an artifact with its storage and its path, or the language mode, with the language when " +
		"the mode is fixed, not both\n"; stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit settings with a mode and an artifact: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
	stdout, stderr, status = runXP(t, checkout, "edit", "settings", "--storage", "local", "--path", "x", "language")
	if want := "xp edit: language takes --mode, and --language when the mode is fixed, not --storage or --path\n"; stdout != "" ||
		!strings.HasPrefix(stderr, want) || status != 2 {
		t.Errorf("xp edit settings language with a storage and a path: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2",
			stdout, stderr, status, want)
	}
}

func TestSettingsAloneWhereTheLabelWouldBeNamesTheSettingsWhereverTheFlagsAreAndAnItemWithThatLabelTakesItsType(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "create", "story", "--iteration", "1", "--criterion", "It works.", "settings", "Named settings")
	asItem := "xp edit: \"settings\" alone edits the settings of the project, which take no flag of a story or a spike; " +
		"a story or a spike labeled settings is edited with its type, as in \"xp edit story --title <title> settings\"\n"
	nothingToChange := "xp edit: needs <artifact> with --storage and --path, or language with --mode\n"

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"edit", "--title", "Renamed", "settings"}, "", asItem, 2},
		{[]string{"edit", "settings", "--title", "Renamed"}, "", asItem, 2},
		{[]string{"edit", "settings"}, "", nothingToChange, 2},
		{[]string{"edit", "--project", "feature-a", "settings"}, "", nothingToChange, 2},
		{[]string{"show", "--deleted", "settings"}, "", "xp show: flag provided but not defined: -deleted\n", 2},
		{[]string{"edit", "story", "--title", "Renamed", "settings"}, "Story settings: Renamed\n", "", 0},
		{[]string{"edit", "--title", "Renamed again", "story", "settings"}, "Story settings: Renamed again\n", "", 0},
		{[]string{"show", "--project", "feature-a", "story", "settings"}, "Story settings: Renamed again\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.HasPrefix(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || !strings.HasPrefix(stderr, run.stderr) ||
			(run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}
