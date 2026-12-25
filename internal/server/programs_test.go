package server_test

import (
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheFirstProjectOfAHostIsCreatedOnlyWithTheProgramsThatThePersonConfirmed(t *testing.T) {
	gittest.HereAndOnWindows(t, func(t *testing.T) {
		home := gittest.IsolateOnANewHost(t)
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		// The editor is of the host too, and is not started.
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", `"`+git+`" --wait`)
		session := connect(t, gittest.NewCheckout(t, origin))
		if refused := callToolError(t, session, "read_backlog", map[string]any{}); !strings.Contains(refused, "create one") || strings.Contains(refused, "confirm") {
			t.Errorf("read_backlog error = %q, want it to work as on any host without a project", refused)
		}

		for range 2 {
			refused := callToolError(t, session, "create_project", map[string]any{"label": "feature-a"})
			for _, want := range []string{"git at " + git, "ask the person", "create_project again with programs {\"git\":" + strconv.Quote(git)} {
				if !strings.Contains(refused, want) {
					t.Errorf("create_project error = %q, want %q in it", refused, want)
				}
			}
		}
		refused := callToolError(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": "/none/git"}})
		if !strings.Contains(refused, filepath.FromSlash("/none/git")+" cannot be git") {
			t.Errorf("create_project with a path of nothing error = %q", refused)
		}
		callToolError(t, session, "create_project", map[string]any{"label": "recover", "programs": map[string]any{"git": git}})
		if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
			t.Error("something was confirmed without the yes of the person")
		}
		callTool(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": git}}, &struct{}{})

		callTool(t, session, "create_project", map[string]any{"label": "feature-b"}, &struct{}{})
		var settings core.Settings
		callTool(t, session, "read_settings", map[string]any{"project": "feature-a"}, &settings)
		if want := (core.Program{Name: "git", Path: git, Confirmed: true}); len(settings.Programs) != len(program.Names()) || settings.Programs[0] != want {
			t.Errorf("read_settings answers the programs %+v, want first %+v", settings.Programs, want)
		}
		if want := []string{git, "--wait"}; !slices.Equal(settings.Editor.Command, want) || settings.Editor.From != "EDITOR" || settings.Editor.Problem != "" {
			t.Errorf("read_settings answers the editor %+v, want %q of EDITOR", settings.Editor, want)
		}
	})
}

func TestAnAnswerSaysThatAnotherGitWasFoundAndTheServerFollowsWhatIsConfirmedWhileItRuns(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	other := gittest.GitOfItsOwn(t, folder)
	checkout := gittest.NewCheckout(t, origin)
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	session := connect(t, checkout)
	var answered struct {
		ProgramNotices []string `json:"program_notices"`
	}

	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &answered)
	if len(answered.ProgramNotices) != 1 || !strings.Contains(answered.ProgramNotices[0], "git at "+other) {
		t.Errorf("create_project answers the notices %q, want one of the other git", answered.ProgramNotices)
	}
	if refused := callToolError(t, session, "read_item", map[string]any{"number": 9}); !strings.Contains(refused, "git at "+other) {
		t.Errorf("read_item error = %q, want also the notice", refused)
	}

	if err := core.ConfirmPrograms(map[string]string{"git": git}); err != nil {
		t.Fatal(err)
	}
	answered.ProgramNotices = nil
	callTool(t, session, "read_backlog", map[string]any{}, &answered)
	if len(answered.ProgramNotices) > 0 {
		t.Errorf("read_backlog after the answer gives the notices %q, want none", answered.ProgramNotices)
	}
}

func TestAServerThatStartedWithNoGitItCouldUseFindsTheRepositoryOnceItIsConfirmed(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	checkout := gittest.NewCheckout(t, origin)
	t.Setenv("PATH", t.TempDir())
	session := connect(t, checkout)
	if refused := callToolError(t, session, "read_backlog", map[string]any{}); !strings.Contains(refused, "git is not installed") {
		t.Errorf("read_backlog error = %q", refused)
	}

	callTool(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": git}}, &struct{}{})
}

func TestTheAssistantIsToldOfTheFolderThatAnEntryOfThePATHMeantBeforeItAsksThePerson(t *testing.T) {
	gittest.IsolateOnANewHost(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	checkout := gittest.NewCheckout(t, origin)
	t.Chdir(checkout)
	other := gittest.GitOfItsOwn(t, checkout)
	t.Setenv("PATH", "."+string(os.PathListSeparator)+os.Getenv("PATH"))
	want := "git at " + other + ` (through the entry "." of the PATH, which is not a whole path: here it means ` + checkout + ", and in another folder it may find another program)"
	session := connect(t, checkout)
	if told := session.InitializeResult().Instructions; !strings.Contains(told, "another git was found: tell the person, with the entry of the PATH that it names, if any, and choose only with their yes;") {
		t.Errorf("the instructions are %q, want the entry of the PATH told before the yes", told)
	}
	if refused := callToolError(t, session, "create_project", map[string]any{"label": "feature-a"}); !strings.Contains(refused, want) {
		t.Errorf("create_project error = %q, want %q in it", refused, want)
	}
	var answered struct {
		ProgramNotices []string `json:"program_notices"`
	}

	callTool(t, session, "create_project", map[string]any{"label": "feature-a", "programs": map[string]any{"git": git}}, &struct{}{})
	callTool(t, session, "read_backlog", map[string]any{}, &answered)
	if len(answered.ProgramNotices) > 0 {
		t.Errorf("read_backlog after the answer gives the notices %q, want none", answered.ProgramNotices)
	}
	config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "xp", "config.toml")
	if err := os.WriteFile(config, []byte("[programs]\ngit = "+strconv.Quote(git)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	callTool(t, session, "read_backlog", map[string]any{}, &answered)
	if len(answered.ProgramNotices) != 1 || !strings.Contains(answered.ProgramNotices[0], want) {
		t.Errorf("read_backlog answers the notices %q, want %q in one", answered.ProgramNotices, want)
	}
}
