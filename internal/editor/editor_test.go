package editor_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/editor"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestAValueIsSplitIntoWordsBySpacesOutsideQuotesAndNothingElseIsRead(t *testing.T) {
	for value, want := range map[string][]string{
		"code --wait":                  {"code", "--wait"},
		"  hx\t":                       {"hx"},
		`"/opt/My Editor/ed" -w`:       {"/opt/My Editor/ed", "-w"},
		`'C:\Program Files\ed.exe' -n`: {`C:\Program Files\ed.exe`, "-n"},
		`a"b c"d 'it"s' "it's"`:        {"ab cd", `it"s`, "it's"},
		`ed ""`:                        {"ed", ""},
		`$HOME/bin/ed ~/x a|b \ c`:     {"$HOME/bin/ed", "~/x", "a|b", `\`, "c"},
	} {
		got, err := editor.Split(value)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Split(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
	for _, value := range []string{`"code --wait`, `ed 'a`} {
		if got, err := editor.Split(value); err == nil {
			t.Errorf("Split(%q) = %q, want a refusal of the quote that is not closed", value, got)
		}
	}
}

// executable puts at the path, with what the system adds to the name of a program, a file that the system takes for
// one, and answers its path. It is never run.
func executable(t *testing.T, path string) string {
	t.Helper()
	path = standin.Named(path)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheEditorOfTheConfigurationComesBeforeVISUALAndEDITOR(t *testing.T) {
	t.Setenv("VISUAL", "hx")
	t.Setenv("EDITOR", "vi")
	chosen, err := editor.Choose(editor.Editor{Program: "code", Args: []string{"--wait"}}, "/etc/xp/config.toml")
	if err != nil || !slices.Equal(chosen.Words(), []string{"code", "--wait"}) {
		t.Errorf("Choose = %q, %v; want code --wait, of the configuration", chosen.Words(), err)
	}
}

func TestVISUALComesBeforeEDITORAndIsTakenAsEDITORIs(t *testing.T) {
	t.Setenv("VISUAL", "code --wait")
	t.Setenv("EDITOR", "vi")
	chosen, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
	if err != nil || !slices.Equal(chosen.Words(), []string{"code", "--wait"}) {
		t.Errorf("Choose = %q, %v; want code --wait, of VISUAL", chosen.Words(), err)
	}
	t.Setenv("VISUAL", "$HOME/ed")
	chosen, _ = editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
	if _, err := chosen.Command(t.Context(), "/x/a.md"); err == nil || !strings.HasPrefix(err.Error(), `the editor "$HOME/ed" of VISUAL="$HOME/ed" cannot be started: `) ||
		!strings.Contains(err.Error(), "xp starts the first word of VISUAL as a program, with no shell") {
		t.Errorf("an editor of VISUAL that is not found: %v", err)
	}
}

func TestEDITORIsTheWholeValueWhenItIsAProgramAndOtherwiseItsWords(t *testing.T) {
	t.Setenv("VISUAL", "")
	folder := filepath.Join(t.TempDir(), "my editors")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	whole := executable(t, filepath.Join(folder, "ed --wait"))
	for value, want := range map[string][]string{
		whole:                {whole},
		"code --wait":        {"code", "--wait"},
		`"` + whole + `" -n`: {whole, "-n"},
	} {
		t.Setenv("EDITOR", value)
		chosen, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
		if err != nil || !slices.Equal(chosen.Words(), want) {
			t.Errorf("Choose with EDITOR=%q = %q, %v; want %q", value, chosen.Words(), err, want)
		}
	}
}

func TestWithNoEditorTheMessageSaysTheThreeWaysToNameOne(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	_, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
	if err == nil || err.Error() != "there is no editor to open; name one with command and args in the table [editor] of /etc/xp/config.toml, or set VISUAL or EDITOR" {
		t.Errorf("Choose with no editor: %v", err)
	}
	t.Setenv("EDITOR", `"code --wait`)
	if _, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml"); err == nil ||
		err.Error() != `EDITOR is "\"code --wait", and it has a " that is not closed; correct it, or name the editor with command and args in the table [editor] of /etc/xp/config.toml` {
		t.Errorf("Choose with a quote that is not closed: %v", err)
	}
}

func TestTheEditorIsStartedItselfWithThePathOfTheFileAfterItsArguments(t *testing.T) {
	program := executable(t, filepath.Join(t.TempDir(), "ed"))
	cmd, err := editor.Editor{Program: program, Args: []string{"--wait", "a b"}}.Command(t.Context(), "/x/it's & $HOME.md")
	if err != nil || cmd.Path != program || !slices.Equal(cmd.Args, []string{program, "--wait", "a b", "/x/it's & $HOME.md"}) {
		t.Errorf("Command = %v %q, %v; want %s with its arguments and the file", cmd.Path, cmd.Args, err, program)
	}
}

func TestAnEditorThatIsNotFoundSaysThatXPStartsItWithNoShell(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "$HOME/bin/ed -f")
	chosen, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = chosen.Command(t.Context(), "/x/a.md")
	if err == nil || !strings.HasPrefix(err.Error(), `the editor "$HOME/bin/ed" of EDITOR="$HOME/bin/ed -f" cannot be started: `) ||
		!strings.HasSuffix(err.Error(), "; xp starts the first word of EDITOR as a program, with no shell, so a $, a ~ or a | in it is not read; "+
			"set EDITOR to a program and its arguments, or name the editor with command and args in the table [editor] of /etc/xp/config.toml") {
		t.Errorf("an editor of EDITOR that is not found: %v", err)
	}
	chosen, err = editor.Choose(editor.Editor{Program: "none-such-editor"}, "/etc/xp/config.toml")
	if err == nil {
		_, err = chosen.Command(t.Context(), "/x/a.md")
	}
	if err == nil || !strings.HasPrefix(err.Error(), `the editor "none-such-editor" of the table [editor] of /etc/xp/config.toml cannot be started: `) {
		t.Errorf("an editor of the configuration that is not found: %v", err)
	}
}

func TestABlankVariableIsAsOneThatIsNotSet(t *testing.T) {
	t.Setenv("VISUAL", " \t")
	t.Setenv("EDITOR", "vi")
	if chosen, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml"); err != nil || !slices.Equal(chosen.Words(), []string{"vi"}) {
		t.Errorf("Choose with a blank VISUAL = %q, %v; want vi, of EDITOR", chosen.Words(), err)
	}
	t.Setenv("EDITOR", "  ")
	if _, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml"); !errors.Is(err, editor.ErrNone) {
		t.Errorf("Choose with both blank: %v, want that there is no editor", err)
	}
}

func TestAnEditorNamedByItsNameAloneIsTheOneOfThePATHAlsoWhereTheCurrentFolderHasAFileOfThatName(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Chdir(t.TempDir())
	folder := t.TempDir()
	t.Setenv("PATH", folder)
	for _, test := range []struct {
		name, value string
		args        []string
	}{
		{"code", "code --wait", []string{"--wait"}},
		{"my ed", "my ed", nil},
	} {
		executable(t, test.name)
		want := executable(t, filepath.Join(folder, test.name))
		t.Setenv("EDITOR", test.value)
		chosen, err := editor.Choose(editor.Editor{}, "/etc/xp/config.toml")
		if err != nil {
			t.Fatal(err)
		}
		cmd, err := chosen.Command(t.Context(), "/x/a.md")
		if err != nil {
			t.Errorf("Command with EDITOR=%q: %v; want %s started", test.value, err, want)
		} else if words := slices.Concat([]string{want}, test.args, []string{"/x/a.md"}); cmd.Path != want || !slices.Equal(cmd.Args, words) {
			t.Errorf("Command with EDITOR=%q starts %s with %q, want %q", test.value, cmd.Path, cmd.Args, words)
		}
	}
}

func TestAnEditorThatOnlyTheCurrentFolderHasIsNotFoundByItsNameAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	executable(t, "code")
	t.Setenv("PATH", t.TempDir())
	err := editor.Editor{Program: "code"}.Startable()
	if err == nil || !strings.Contains(err.Error(), exec.ErrNotFound.Error()) {
		t.Errorf("Startable = %v, want %v", err, exec.ErrNotFound)
	}
}
