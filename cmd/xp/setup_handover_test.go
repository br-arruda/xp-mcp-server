package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// assistantsOf gives the host Claude Code and Codex, with the files given, and puts this program in the PATH as xp.
func assistantsOf(t *testing.T, claude, codex string) (checkout, home string) {
	t.Helper()
	checkout, root, calls := onANewHostWith(t, nil)
	home = filepath.Dir(filepath.Dir(filepath.Dir(root)))
	mustWrite(t, filepath.Join(home, ".claude.json"), claude)
	mustWrite(t, filepath.Join(home, ".codex", "config.toml"), codex)
	itself, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(itself, filepath.Join(filepath.Dir(calls), standin.Named("xp"))); err != nil {
		t.Fatal(err)
	}
	return checkout, home
}

const toPasteInMise = `To declare xp in %s, joining the tables it already has, paste:
  [tool_alias]
  xp = "github:br-arruda/xp-mcp-server"

  [settings]
  minimum_release_age_excludes = ["xp"]

  [tools.xp]
  version = "latest"
  bin = "xp"
`

func TestSetupEndsWithWhatOnlyThePersonCanDoWithTheCommandToPaste(t *testing.T) {
	checkout, _ := assistantsOf(t, `{"mcpServers": {}}`, "model = \"o9\"\n")
	mustWrite(t, filepath.Join(checkout, "mise.toml"), "[tools]\ngo = \"1.27\"\n")

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	want := "Declined the hooks on this machine\n" +
		"To register xp in Claude Code, paste:\n  claude mcp add --scope user xp -- xp mcp\n" +
		"To register xp in Codex, paste:\n  codex mcp add xp -- xp mcp\n" +
		strings.ReplaceAll(toPasteInMise, "%s", filepath.Join(checkout, "mise.toml"))
	if !strings.HasSuffix(printed, want) {
		t.Errorf("xp setup printed\n%s\nwant it to end with\n%s", printed, want)
	}
}

func TestSetupListsNothingThatIsDone(t *testing.T) {
	checkout, _ := assistantsOf(t, `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`, "[mcp_servers.xp]\ncommand = \"xp\"\nargs = [\"mcp\"]\n")
	mustWrite(t, filepath.Join(checkout, "mise.toml"), "[tools]\nxp = \"latest\"\n")

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	if !strings.HasSuffix(printed, "Declined the hooks on this machine\n") {
		t.Errorf("xp setup printed\n%s\nwant nothing after what it did", printed)
	}
}

func TestSetupSaysUnknownOfAnAssistantWhoseFileCannotBeReadAndWritesInNone(t *testing.T) {
	claude, codex := `{"mcpServers": `, "[mcp_servers.xp\n"
	checkout, home := assistantsOf(t, claude, codex)

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "It is unknown whether it is needed, because "+filepath.Join(home, ".claude.json")+" cannot be read: ",
		"\nTo register xp in Claude Code, paste:\n  claude mcp add --scope user xp -- xp mcp\n",
		"It is unknown whether it is needed, because "+filepath.Join(home, ".codex", "config.toml")+" cannot be read: ",
		"\nTo register xp in Codex, paste:\n  codex mcp add xp -- xp mcp\n")
	if read := mustRead(t, filepath.Join(home, ".claude.json")); read != claude {
		t.Errorf("~/.claude.json is now %q, want it as it was", read)
	}
	if read := mustRead(t, filepath.Join(home, ".codex", "config.toml")); read != codex {
		t.Errorf("~/.codex/config.toml is now %q, want it as it was", read)
	}
}

func TestSetupInJSONCarriesWhatOnlyThePersonCanDoWithItsStateAndCommand(t *testing.T) {
	checkout, _ := assistantsOf(t, `{"mcpServers": `, "")

	printed := mustRun(t, checkout, "setup", "--decline-hooks", "--output", "json")

	var setup struct {
		ForThePerson []struct{ What, State, Command, Why string } `json:"for_the_person"`
	}
	if err := json.Unmarshal([]byte(printed), &setup); err != nil {
		t.Fatal(err)
	}
	steps := setup.ForThePerson
	if len(steps) != 2 || steps[0].What != "register xp in Claude Code" || steps[0].State != "unknown" || steps[0].Why == "" ||
		steps[1].What != "register xp in Codex" || steps[1].State != "missing" || steps[1].Command != "codex mcp add xp -- xp mcp" {
		t.Errorf("xp setup --output json printed %s, want Claude Code unknown and Codex missing, each with its command", printed)
	}
}

// As a shim of a manager of versions does: the PATH finds by the name another file, which runs this program by it.
func TestSetupBehindAShimNamesThisProgramByTheName(t *testing.T) {
	checkout, root, _ := onANewHostWith(t, nil)
	home := filepath.Dir(filepath.Dir(filepath.Dir(root)))
	mustWrite(t, filepath.Join(home, ".claude.json"), "{}")
	shims := t.TempDir()
	if err := os.WriteFile(filepath.Join(shims, standin.Named("xp")), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	calledBy := os.Args[0]
	os.Args[0] = "xp"
	t.Cleanup(func() { os.Args[0] = calledBy })

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "\n  claude mcp add --scope user xp -- xp mcp\n")
}

func TestSetupNamesThisProgramByItsFullPathWhenThePATHDoesNotFindIt(t *testing.T) {
	checkout, root, _ := onANewHostWith(t, nil)
	home := filepath.Dir(filepath.Dir(filepath.Dir(root)))
	mustWrite(t, filepath.Join(home, ".claude.json"), "{}")
	itself, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "\n  claude mcp add --scope user xp -- "+itself+" mcp\n")
}

func TestSetupFindsItselfAndTheAssistantsInThePATHWhateverTheFolderWhereItRunsHas(t *testing.T) {
	checkout, _, calls := onANewHostWith(t, nil)
	inThePATH := filepath.Dir(calls)
	itself, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(itself, filepath.Join(inThePATH, standin.Named("xp"))); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		filepath.Join(inThePATH, "claude"), filepath.Join(checkout, "claude"), filepath.Join(checkout, "codex"), filepath.Join(checkout, "xp"),
	} {
		if err := os.WriteFile(standin.Named(file), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	checkSeen(t, printed, 0, 0, "\n  claude mcp add --scope user xp -- xp mcp\n")
	if strings.Contains(printed, "in Codex") {
		t.Errorf("xp setup printed\n%s\nwant nothing of Codex, which only the folder where it runs has", printed)
	}
}

// settingsThatRefuseXP has the settings of the person refuse the server of the project, and answers the file.
func settingsThatRefuseXP(t *testing.T) (checkout, settings string) {
	t.Helper()
	checkout, home := assistantsOf(t, `{"mcpServers": {}}`, "")
	mustWrite(t, filepath.Join(checkout, ".mcp.json"), `{"mcpServers": {"xp": {"command": "xp", "args": ["mcp"]}}}`)
	settings = filepath.Join(home, ".claude", "settings.json")
	mustWrite(t, settings, `{"disabledMcpjsonServers": ["xp"]}`)
	return checkout, settings
}

func toOpen(settings, editor string) string {
	return "To open " + settings + " and take the server xp of .mcp.json out of its disabledMcpjsonServers, paste:\n  " + editor + " " + shell.Word(settings) + "\n"
}

func TestSetupOpensAFileOfSettingsInTheEditorThatThePersonNamed(t *testing.T) {
	checkout, settings := settingsThatRefuseXP(t)
	editor, _ := editorThatHears(t, filepath.Join(t.TempDir(), "code"))
	mustWrite(t, configFile(), "[editor]\ncommand = "+strconv.Quote(editor)+"\nargs = [\"--wait\"]\n")

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	if want := toOpen(settings, shell.Word(editor)+" --wait"); !strings.Contains(printed, want) {
		t.Errorf("xp setup printed\n%s\nwant in it\n%s", printed, want)
	}
}

func TestSetupOpensAFileOfSettingsInTheEditorOfTheSystemWhenTheOneNamedCannotBeStarted(t *testing.T) {
	checkout, settings := settingsThatRefuseXP(t)
	t.Setenv("EDITOR", "$HOME/bin/ed")

	printed := mustRun(t, checkout, "setup", "--decline-hooks")

	if want := toOpen(settings, map[bool]string{true: "notepad", false: "vi"}[system.Windows()]); !strings.Contains(printed, want) {
		t.Errorf("xp setup printed\n%s\nwant in it\n%s", printed, want)
	}
}
