package main_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// aFolderThatJSONEscapes has in its path a character that an answer in JSON writes otherwise: \ on Windows, " here.
// No link is in its path, as one is in the path of the temporary folder of macOS: Linux tells a program where it is with
// the links followed, and macOS by the path that it was called by.
func aFolderThatJSONEscapes(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return t.TempDir()
	}
	temporary, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(temporary, `the "xp"`)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

func buildRelease(t *testing.T, path, version string) {
	t.Helper()
	flags := "-X main.version=" + version + " -X main.commit=1a2b3c4 -X main.date=2026-12-15T17:04:44Z"
	if output, err := exec.Command("go", "build", "-ldflags", flags, "-o", path, ".").CombinedOutput(); err != nil {
		t.Fatalf("building xp with %s: %v\n%s", flags, err, output)
	}
}

func startedBy(t *testing.T, server *exec.Cmd) *mcp.ClientSession {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	server.Dir = checkout
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: server}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestAServerWhoseBinaryWasReplacedByAnotherReleaseSaysInEachAnswerAndRefusalToRestart(t *testing.T) {
	folder := aFolderThatJSONEscapes(t)
	installed, next := filepath.Join(folder, standin.Named("xp")), filepath.Join(folder, standin.Named("xp.next"))
	buildRelease(t, installed, "0.8.0")
	buildRelease(t, next, "0.9.0")
	session := startedBy(t, exec.Command(installed, "mcp"))

	before := callTool(t, session, "read_backlog", map[string]any{})
	replace(t, installed, next)
	assertToldToRestart(t, session, before, installed)
}

// As a shim of a manager of versions does: the binary is called by a name that the PATH finds as another file.
func TestAServerCalledByANameThatThePATHFindsAsAnotherFileWatchesTheBinaryItIs(t *testing.T) {
	folder, shims := aFolderThatJSONEscapes(t), t.TempDir()
	installed, next := filepath.Join(folder, standin.Named("xp")), filepath.Join(folder, standin.Named("xp.next"))
	buildRelease(t, installed, "0.8.0")
	buildRelease(t, next, "0.9.0")
	if err := os.WriteFile(filepath.Join(shims, standin.Named("xp")), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	server := exec.Command(installed, "mcp")
	server.Args[0] = "xp"
	session := startedBy(t, server)

	before := callTool(t, session, "read_backlog", map[string]any{})
	replace(t, installed, next)
	assertToldToRestart(t, session, before, installed)
}

// replace puts next where running is as an installation does on Windows, which lets a running binary, and a link to
// its folder, be moved aside but not written over.
func replace(t *testing.T, running, next string) {
	t.Helper()
	if err := os.Rename(running, running+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, running); err != nil {
		t.Fatal(err)
	}
}

// As mise installs a release: a link to the folder of the latest, which an update points to a new folder, leaving
// the old binary where it was.
func TestAServerStartedFromThePathThroughALinkThatWasPointedToAnotherReleaseSaysToRestart(t *testing.T) {
	installs := aFolderThatJSONEscapes(t)
	for _, version := range []string{"0.8.0", "0.9.0"} {
		buildRelease(t, filepath.Join(installs, version, standin.Named("xp")), version)
	}
	latest := filepath.Join(installs, "latest")
	if err := os.Symlink("0.8.0", latest); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", latest+string(os.PathListSeparator)+os.Getenv("PATH"))
	session := startedBy(t, exec.Command("xp", "mcp"))

	before := callTool(t, session, "read_backlog", map[string]any{})
	if err := os.Symlink("0.9.0", latest+".next"); err != nil {
		t.Fatal(err)
	}
	replace(t, latest, latest+".next")
	assertToldToRestart(t, session, before, filepath.Join(latest, standin.Named("xp")))
}

func assertToldToRestart(t *testing.T, session *mcp.ClientSession, before, started string) {
	t.Helper()
	answers := []string{
		noticesOf(t, callTool(t, session, "read_backlog", map[string]any{})),
		noticesOf(t, callTool(t, session, "read_backlog", map[string]any{})),
		callToolError(t, session, "read_item", map[string]any{"number": 99}),
	}

	if strings.Contains(before, "restart") {
		t.Errorf("before the replacement read_backlog answered %s, want no notice to restart", before)
	}
	notice := "this server runs xp 0.8.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z), and " + started +
		", which it was started from, is now xp 0.9.0 (commit 1a2b3c4, built 2026-12-15T17:04:44Z); restart the assistant to use the new one"
	for _, answer := range answers {
		if !strings.Contains(answer, notice) {
			t.Errorf("after the replacement the server answered %s, want %q in it", answer, notice)
		}
	}
}

func noticesOf(t *testing.T, answer string) string {
	t.Helper()
	var read struct {
		ProgramNotices []string `json:"program_notices"`
	}
	if err := json.Unmarshal([]byte(answer), &read); err != nil {
		t.Fatalf("the answer %s is not JSON: %v", answer, err)
	}
	return strings.Join(read.ProgramNotices, "\n")
}
