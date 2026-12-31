package main_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// marked is a folder of the records with what cmd.exe would read in a path that is not quoted, or expand in one that
// is: after the & comes the name of a program, which cmd.exe would run if it split the line there.
const marked = "rec &tattle ^ %OS% it's"

// batchEditorInAFolderWithASpace puts a stand-in editor behind a batch file of the shape of the code.cmd of VS Code, in
// a folder with a space, names it with the arguments in the configuration, and keeps the records in the marked folder. It
// answers the folder of the records of the organization.
func batchEditorInAFolderWithASpace(t *testing.T, play standin.Play, args string) (records string) {
	t.Helper()
	home := gittest.IsolateFromTheUser(t)
	folder := filepath.Join(t.TempDir(), "my editor")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	standin.Program(t, filepath.Join(folder, "editor"), play)
	batch := filepath.Join(folder, "code.cmd")
	mustWrite(t, batch, "@echo off\r\n\"%~dp0editor.exe\" %*\r\nexit /b %ERRORLEVEL%\r\n")
	nothingElse := t.TempDir()
	t.Setenv("PATH", nothingElse+string(os.PathListSeparator)+os.Getenv("PATH"))
	standin.Program(t, filepath.Join(nothingElse, "tattle"), func(call *standin.Call) standin.Then {
		t.Errorf("cmd.exe ran %s %q, out of the path of the file", call.Program, call.Args)
		return standin.Exit(0)
	})
	written := strings.Replace(configOf(t), "[hooks]\n", "[hooks]\n\"~/"+marked+"/acme\" = false\n", 1)
	mustWrite(t, configFile(), "folder = \"~/"+marked+"\"\n"+written+"\n[editor]\ncommand = '"+batch+"'\nargs = "+args+"\n")
	t.Setenv("TMPDIR", t.TempDir())
	return filepath.Join(home, marked, "acme")
}

func TestABatchEditorInAFolderWithASpaceGetsAPathWithMarksWholeAndNothingElseRuns(t *testing.T) {
	heard := make(chan []string, 1)
	records := batchEditorInAFolderWithASpace(t, func(call *standin.Call) standin.Then {
		heard <- call.Args
		return standin.Exit(replaces(t, "", "Story one", "Edited")(call))
	}, `["--wait", "a b & c ^ it's"]`)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if !strings.HasPrefix(stdout, "# Story 1: Edited\n") || stderr != "" || status != 0 {
		t.Errorf("xp edit with a batch editor: printed %q, error output %q, exit status %d; want the story edited", stdout, stderr, status)
	}
	got := <-heard
	if file := got[len(got)-1]; !slices.Equal(got[:len(got)-1], []string{"--wait", "a b & c ^ it's"}) ||
		!strings.HasPrefix(file, filepath.Join(records, ".drafts")+string(filepath.Separator)) {
		t.Errorf("the editor was given %q, want its arguments and then the draft in %s", got, filepath.Join(records, ".drafts"))
	}
}

func TestAnArgumentOfABatchEditorThatCmdWouldExpandIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	batchEditorInAFolderWithASpace(t, func(*standin.Call) standin.Then {
		t.Error("the editor was started")
		return standin.Exit(1)
	}, `["--wait", "%OS%"]`)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	stdout, stderr, status := runXP(t, checkout, "edit", "1")

	if !strings.HasPrefix(stderr, `xp edit: the argument "%OS%" of the editor `) || !strings.Contains(stderr, `code.cmd, a batch file, has a %, which cmd.exe would take for a variable; change the table [editor] of `) ||
		strings.Contains(stderr, "kept in") || stdout != "" || status != 1 {
		t.Errorf("xp edit with an argument that cmd.exe would expand: printed %q, error output %q, exit status %d; want the refusal before any draft", stdout, stderr, status)
	}
}
