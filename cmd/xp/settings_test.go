package main_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const sections = "| SECTION | HEADING |\n| --- | --- |\n| acceptance_criteria | Acceptance criteria |\n" +
	"| decisions | Decisions |\n| evidence | Evidence |\n| findings | Findings |\n| result | Result |\n| root_cause | Root cause |\n| uncertainties | Uncertainties |\n"

// programsOfTheTest is how the programs are shown where only git was confirmed.
func programsOfTheTest(t *testing.T) string {
	t.Helper()
	shown := "\n| PROGRAM | CONFIRMED | PATH |\n| --- | --- | --- |\n"
	for _, name := range program.Names() {
		path, err := exec.LookPath(name)
		if err != nil {
			path = "not found"
		}
		shown += fmt.Sprintf("| %s | %s | %s |\n", name, map[bool]string{true: "yes", false: "no"}[name == "git"], xp.Inline(path))
	}
	return shown
}

func TestShowSettingsPrintsWhereEachArtifactLivesInATableOrAsTheToolAnswers(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		gittest.IsolateFromTheUser(t)
		checkout := gittest.NewCheckout(t, origin)
		projectWithAStory(t, checkout, "feature-a")

		stdout, stderr, status := runXP(t, checkout, "show", "settings")

		want := "# Project feature-a\n\n- **Records:** " + xp.Inline(recordPath("feature-a")) + "\n\n" +
			"| ARTIFACT | STORAGE | PATH | RESOLVED |\n| --- | --- | --- | --- |\n" +
			"| project_document | repository | docs/project.md | docs/project.md |\n" +
			"| decisions | repository | docs/decisions/ | docs/decisions/ |\n" +
			"| contracts | repository | docs/ | docs/ |\n" +
			"| spikes | local | | " + xp.Inline(recordPath("feature-a/spikes/KNNN")) + " |\n" +
			"\n- **Language of the records:** repository\n- **Worktrees:** used\n- **Visibility of the records:** private\n- **Citations of items:** when_public, so the texts for others name no item\n\n" + sections + programsOfTheTest(t) + editorOfTheTest()
		if unpadded(stdout) != want || stderr != "" || status != 0 {
			t.Errorf("xp show settings: printed %q, error output %q, exit status %d; want %q, nothing and 0", stdout, stderr, status, want)
		}

		for _, args := range [][]string{
			{"show", "settings", "--output", "json", "--project", "feature-a"},
			{"show", "--output", "json", "settings"},
		} {
			stdout, stderr, status = runXP(t, checkout, args...)

			var answered core.Settings
			if err := json.Unmarshal([]byte(stdout), &answered); err != nil || stderr != "" || status != 0 ||
				answered.Project != "feature-a" || len(answered.Storage) != 4 || answered.Sections["findings"] != "Findings" || answered.Language.Mode != "repository" || answered.Version == "" {
				t.Errorf("xp %v: printed %q (%v), error output %q, exit status %d; want the settings as the tool answers them",
					args, stdout, err, stderr, status)
			}
		}
		if stdout, _, _ := runXP(t, checkout, "show", "settings", "--output", "yaml"); !strings.Contains(stdout, "artifact: spikes\n") {
			t.Errorf("xp show settings --output yaml printed %q, want the settings as YAML", stdout)
		}
	})
}

func TestShowSettingsPrintsTheFolderThatTheConfigurationOfTheHostSaysAndABrokenOneRefusesEveryCommand(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	path := filepath.Join(home, ".config/xp/config.toml")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("folder = \"~/records\"\n"+gittest.Programs(t)), 0o600)); err != nil {
		t.Fatal(err)
	}
	if _, stderr, status := runXP(t, checkout, "create", "project", "feature-a"); status != 0 {
		t.Fatal(stderr)
	}

	if shown, want := mustRun(t, checkout, "show", "settings"), "\n- **Records:** "+xp.Inline(filepath.Join(home, "records/acme/projects/feature-a"))+"\n"; !strings.Contains(shown, want) {
		t.Errorf("xp show settings printed %q, want %q", shown, want)
	}

	if err := os.WriteFile(path, []byte("folder = \"~/records\"\nremotes = \"/a\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"show", "settings"}, {"create", "project", "feature-b"}, {"list", "projects"}} {
		stdout, stderr, status := runXP(t, checkout, args...)
		if want := "xp " + args[0] + ": " + path + `:2: the key "remotes" is unknown; write it as in:` + "\n"; stdout != "" || !strings.HasPrefix(stderr, want) || status != 1 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want nothing, %q and 1", args, stdout, stderr, status, want)
		}
	}
	if _, err := os.Stat(recordPath("")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the usual folder: %v, want none", err)
	}
}

func TestEditSettingsChangesOneArtifactReadingTheVersionItselfAndSaysNoFileMoved(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--storage", "repository", "--path", "docs/adr/", "decisions")

	changed := "| decisions | repository | docs/adr/ | docs/adr/ |\n"
	moved := "No file was moved: what is at the old destination stays there.\n"
	if !strings.Contains(unpadded(stdout), changed) || !strings.HasSuffix(stdout, "\n"+moved) || stderr != "" || status != 0 {
		t.Errorf("xp edit settings: printed %q, error output %q, exit status %d; want the settings with %q and then %q",
			stdout, stderr, status, changed, moved)
	}
	if shown, _, _ := runXP(t, checkout, "show", "settings"); !strings.Contains(unpadded(shown), changed) {
		t.Errorf("xp show settings after the edit printed %q, want %q", shown, changed)
	}
	stdout, stderr, status = runXP(t, checkout, "edit", "--project", "feature-a", "settings", "--storage", "github", "--path", "docs/", "decisions")
	if want := `xp edit: the storage "github" is neither repository nor local` + "\n"; stdout != "" || stderr != want || status != 1 {
		t.Errorf("xp edit settings with another storage: printed %q, error output %q, exit status %d; want nothing, %q and 1",
			stdout, stderr, status, want)
	}
}

func TestEditSettingsChangesTheHeadingOfASection(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	changed := mustRun(t, checkout, "edit", "settings", "--heading", "Descobertas", "findings")
	_, stderr, status := runXP(t, checkout, "edit", "settings", "--heading", "Criteria", "acceptance_criteria")

	if !strings.Contains(unpadded(changed), "\n| findings | Descobertas |\n") {
		t.Errorf("xp edit settings --heading printed %q, want the new heading", changed)
	}
	if !strings.Contains(stderr, "in the records 1") || status != 1 {
		t.Errorf("xp edit settings of a heading in use: error output %q, exit status %d; want the records that have it and 1", stderr, status)
	}
}

func TestEditSettingsChangesTheLanguageOfTheRecordsSayingNothingAboutFiles(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		gittest.IsolateFromTheUser(t)
		checkout := gittest.NewCheckout(t, origin)
		projectWithAStory(t, checkout, "feature-a")

		stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--mode", "fixed", "--language", "Português do Brasil", "language")

		want := "\n- **Language of the records:** fixed, Português do Brasil\n- **Worktrees:** used\n- **Visibility of the records:** private\n- **Citations of items:** when_public, so the texts for others name no item\n\n" + sections + programsOfTheTest(t) + editorOfTheTest()
		if !strings.HasSuffix(unpadded(stdout), "\n"+want) || strings.Contains(stdout, "No file was moved") || stderr != "" || status != 0 {
			t.Errorf("xp edit settings language: printed %q, error output %q, exit status %d; want the settings ending in %q, "+
				"nothing about files", stdout, stderr, status, want)
		}
		if shown, _, _ := runXP(t, checkout, "show", "settings"); !strings.HasSuffix(unpadded(shown), want) {
			t.Errorf("xp show settings after the edit printed %q, want it to end in %q", shown, want)
		}
		stdout, _, _ = runXP(t, checkout, "edit", "settings", "--output", "json", "--mode", "user", "language")
		var answered core.Settings
		if err := json.Unmarshal([]byte(stdout), &answered); err != nil || answered.Language != (core.Language{Mode: "user"}) {
			t.Errorf("xp edit settings --output json --mode user language printed %q (%v), want the settings with the mode user", stdout, err)
		}
		stdout, stderr, status = runXP(t, checkout, "edit", "settings", "--mode", "user", "--storage", "local", "--path", "spikes/", "spikes")
		if want := "xp edit: give one change: an artifact with its storage and its path, or the language mode, with the language when " +
			"the mode is fixed, or the worktrees, the visibility or the citations, or a section with its heading\n"; stdout != "" || stderr != want || status != 1 {
			t.Errorf("xp edit settings with a mode and an artifact: printed %q, error output %q, exit status %d; want nothing, %q and 1",
				stdout, stderr, status, want)
		}
		stdout, stderr, status = runXP(t, checkout, "edit", "settings", "--storage", "local", "--path", "x", "language")
		if want := "xp edit: language takes --mode, and --language when the mode is fixed, and no other flag\n"; stdout != "" ||
			!strings.HasPrefix(stderr, want) || status != 2 {
			t.Errorf("xp edit settings language with a storage and a path: printed %q, error output %q, exit status %d; want nothing, %q with the usage and 2",
				stdout, stderr, status, want)
		}
	})
}

func TestEditSettingsSaysThatTheProjectUsesNoWorktrees(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--mode", "none", "worktrees")

	if !strings.Contains(stdout, "- **Worktrees:** none\n") || stderr != "" || status != 0 {
		t.Errorf("xp edit settings --mode none worktrees: printed %q, error output %q, exit status %d; want the settings with no worktrees", stdout, stderr, status)
	}
	for _, args := range [][]string{{"worktrees"}, {"--mode", "none", "--storage", "local", "worktrees"}} {
		if _, stderr, status := runXP(t, checkout, append([]string{"edit", "settings"}, args...)...); status != 2 ||
			!strings.HasPrefix(stderr, "xp edit: worktrees takes --mode, used or none, and no other flag\n") {
			t.Errorf("xp edit settings %v: error output %q, exit status %d; want what worktrees takes and 2", args, stderr, status)
		}
	}
}

func TestEditSettingsSaysThatTheRecordsArePublicAndWhetherItemsAreCited(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for _, run := range []struct{ mode, setting, want string }{
		{"public", "visibility", "- **Visibility of the records:** public\n- **Citations of items:** when_public, so the texts for others cite an item by its link\n"},
		{"never", "citations", "- **Visibility of the records:** public\n- **Citations of items:** never, so the texts for others name no item\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, "edit", "settings", "--mode", run.mode, run.setting)
		if !strings.Contains(stdout, run.want) || stderr != "" || status != 0 {
			t.Errorf("xp edit settings --mode %s %s: printed %q, error output %q, exit status %d; want %q", run.mode, run.setting, stdout, stderr, status, run.want)
		}
	}
	for setting, says := range map[string]string{"visibility": "private or public", "citations": "when_public, always or never"} {
		if _, stderr, status := runXP(t, checkout, "edit", "settings", setting); status != 2 ||
			!strings.HasPrefix(stderr, "xp edit: "+setting+" takes --mode, "+says+", and no other flag\n") {
			t.Errorf("xp edit settings %s: error output %q, exit status %d; want what it takes and 2", setting, stderr, status)
		}
	}
}

func TestSettingsNamesTheSettingsBeforeOrAfterTheirFlagsAndTakesNoFlagOfAnItem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	nothingToChange := "xp edit: needs <artifact> with --storage and --path, language, worktrees, visibility or citations with --mode, or <section> with --heading, or --program alone\n"

	for _, run := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"edit", "settings", "--title", "Renamed"}, "", "xp edit: flag provided but not defined: -title\n", 2},
		{[]string{"show", "settings", "--deleted"}, "", "xp show: flag provided but not defined: -deleted\n", 2},
		{[]string{"edit", "settings"}, "", nothingToChange, 2},
		{[]string{"edit", "--project", "feature-a", "settings"}, "", nothingToChange, 2},
		{[]string{"show", "--output", "yaml", "settings"}, "citations: when_public\neditor:\n  command:\n", "", 0},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if !strings.HasPrefix(stdout, run.stdout) || (run.stdout == "") != (stdout == "") || !strings.HasPrefix(stderr, run.stderr) ||
			(run.stderr == "") != (stderr == "") || status != run.status {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, %q and %d",
				run.args, stdout, stderr, status, run.stdout, run.stderr, run.status)
		}
	}
}

// editorOfTheTest is how the editor that every test starts with is shown.
func editorOfTheTest() string {
	return "\n- **Editor:** " + xp.Inline(asAWord(os.Getenv("EDITOR"))) + ", from EDITOR\n"
}

// asAWord is a word of the editor as it is shown, in quotes when it has a blank.
func asAWord(word string) string {
	if strings.ContainsAny(word, " \t") {
		return `"` + word + `"`
	}
	return word
}

func TestShowSettingsShowsTheEditorThatXPWouldOpenAndWhereItWasNamedInEveryFormat(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	program := os.Getenv("EDITOR")
	shown := asAWord(program)
	inTheTable := "the table [editor] of " + configFile()
	none := "there is no editor to open; name one with command and args in the table [editor] of " + configFile() + ", or set VISUAL or EDITOR"

	for _, host := range []struct {
		name, visual, editor, table string
		shown                       string
		want                        core.HostEditor
	}{
		{name: "EDITOR alone", editor: `"` + program + `" --wait`, shown: shown + " --wait, from EDITOR",
			want: core.HostEditor{Command: []string{program, "--wait"}, From: "EDITOR"}},
		{name: "VISUAL before EDITOR", visual: program, editor: "none", shown: shown + ", from VISUAL",
			want: core.HostEditor{Command: []string{program}, From: "VISUAL"}},
		{name: "the table before both", visual: "none", editor: "none", shown: shown + ` --wait "a b", from ` + inTheTable,
			table: "\n[editor]\ncommand = " + strconv.Quote(program) + "\nargs = [\"--wait\", \"a b\"]\n",
			want:  core.HostEditor{Command: []string{program, "--wait", "a b"}, From: inTheTable}},
		{name: "none, with blanks", visual: " ", shown: "none", want: core.HostEditor{Problem: none}},
	} {
		t.Run(host.name, func(t *testing.T) {
			t.Setenv("VISUAL", host.visual)
			t.Setenv("EDITOR", host.editor)
			mustWrite(t, configFile(), gittest.Programs(t)+host.table)

			stdout, stderr, status := runXP(t, checkout, "show", "settings")

			want := "\n- **Editor:** " + xp.Inline(host.shown) + "\n"
			if host.want.Problem != "" {
				want += "\n" + xp.Inline(host.want.Problem) + "\n"
			}
			if !strings.HasSuffix(stdout, want) || stderr != "" || status != 0 {
				t.Errorf("xp show settings: printed %q, error output %q, exit status %d; want it to end with %q", stdout, stderr, status, want)
			}
			stdout, stderr, status = runXP(t, checkout, "show", "settings", "--output", "json")
			var answered core.Settings
			if err := json.Unmarshal([]byte(stdout), &answered); err != nil || !reflect.DeepEqual(answered.Editor, host.want) || stderr != "" || status != 0 {
				t.Errorf("xp show settings --output json: printed %q (%v), error output %q, exit status %d; want the editor %+v",
					stdout, err, stderr, status, host.want)
			}
		})
	}
	t.Setenv("VISUAL", program)
	if stdout, _, _ := runXP(t, checkout, "show", "settings", "--output", "yaml"); !strings.Contains(stdout, "editor:\n  command:\n  - "+program+"\n  from: VISUAL\n") {
		t.Errorf("xp show settings --output yaml printed %q, want the editor as YAML", stdout)
	}
}

func TestShowSettingsShowsAnEditorThatCannotBeStartedWithTheReason(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	for value, named := range map[string]struct{ shown, reason string }{
		"$HOME/bin/ed --wait": {"$HOME/bin/ed --wait", `the editor "$HOME/bin/ed" of EDITOR="$HOME/bin/ed --wait" cannot be started: `},
		// What cannot be split is one word, as it was named.
		"'ed --wait": {`"'ed --wait"`, `EDITOR is "'ed --wait", and it has a ' that is not closed; `},
	} {
		reason := named.reason
		t.Setenv("EDITOR", value)

		stdout, stderr, status := runXP(t, checkout, "show", "settings")

		shown, problem, found := strings.Cut(stdout, "\n- **Editor:** "+xp.Inline(named.shown)+", from EDITOR\n\n")
		if !found || !strings.HasPrefix(problem, xp.Inline(reason)) || !strings.HasSuffix(problem, "\n") || stderr != "" || status != 0 {
			t.Errorf("xp show settings with EDITOR=%s: printed %q, error output %q, exit status %d; want the editor and then %q",
				value, shown+problem, stderr, status, reason)
		}
		stdout, _, _ = runXP(t, checkout, "show", "settings", "--output", "json")
		var answered core.Settings
		if err := json.Unmarshal([]byte(stdout), &answered); err != nil || answered.Editor.From != "EDITOR" || !strings.HasPrefix(answered.Editor.Problem, reason) {
			t.Errorf("xp show settings --output json with EDITOR=%s printed %q (%v), want the editor of EDITOR with %q", value, stdout, err, reason)
		}
	}
}
