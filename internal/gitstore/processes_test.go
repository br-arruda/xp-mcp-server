package gitstore_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const writerRoot = "GITSTORE_TEST_ROOT"

func TestWriterProcess(t *testing.T) {
	root := os.Getenv(writerRoot)
	if root == "" {
		t.Skip("run only by the tests that need another process")
	}
	store := gitstore.New(root, "acme/repo")
	name, _, _ := strings.Cut(os.Getenv("GITSTORE_TEST_WRITES"), ":")
	_, count, _ := strings.Cut(os.Getenv("GITSTORE_TEST_WRITES"), ":")
	writes, err := strconv.Atoi(count)
	if err != nil {
		t.Fatal(err)
	}
	for n := range writes {
		line := fmt.Sprintf("- %s %d\n", name, n)
		err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
			var change gitstore.Change
			for _, path := range []string{story, "sample/it01/S002.md"} {
				content, err := fs.ReadFile(tree, path)
				if err != nil {
					return change, err
				}
				change.Files = append(change.Files, records.File{Path: path, Content: append(content, line...)})
			}
			change.Message = line
			return change, nil
		}, noAnswer)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Print("written " + line)
	}
}

func writerProcess(root, name string, writes int) (*exec.Cmd, *bytes.Buffer) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
	cmd.Env = append(os.Environ(), writerRoot+"="+root, fmt.Sprintf("GITSTORE_TEST_WRITES=%s:%d", name, writes))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	return cmd, &output
}

func accepted(output string) []string {
	var lines []string
	for lined := bufio.NewScanner(strings.NewReader(output)); lined.Scan(); {
		if line, isWrite := strings.CutPrefix(lined.Text(), "written "); isWrite {
			lines = append(lines, line)
		}
	}
	return lines
}

func checkHolds(t *testing.T, root string, lines []string) {
	t.Helper()
	for _, path := range []string{story, "sample/it01/S002.md"} {
		content, err := os.ReadFile(filepath.Join(root, "acme/repo", path))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range lines {
			if strings.Count(string(content), line+"\n") != 1 {
				t.Errorf("%s does not hold %q once", path, line)
			}
		}
	}
	checkStatus(t, root, "")
	gittest.Git(t, root, "fsck", "--strict")
}

func TestProcessesThatWriteAtOnceLoseNothing(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	const each = 15
	var lines []string
	first, firstOutput := writerProcess(root, "first", each)
	second, secondOutput := writerProcess(root, "second", each)

	if err := errors.Join(first.Start(), second.Start(), first.Wait(), second.Wait()); err != nil {
		t.Fatalf("a writer failed: %v\n%s\n%s", err, firstOutput, secondOutput)
	}

	lines = append(accepted(firstOutput.String()), accepted(secondOutput.String())...)
	if len(lines) != 2*each {
		t.Errorf("%d writes were accepted, want %d", len(lines), 2*each)
	}
	checkHolds(t, root, lines)
	if count := len(commits(t, root)); count != 4+2*each {
		t.Errorf("%d commits, want one for each write and no other", count)
	}
}

func TestACommandKilledAtAnyMomentLosesNothingAndTheNextOneGoesOn(t *testing.T) {
	store, root := sample(t)
	mustWrite(t, store, "create story", "sample/it01/S002.md", before)
	var lines []string
	for round := range 25 {
		process, output := writerProcess(root, fmt.Sprint("round ", round, " line"), 1000)
		if err := process.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(40+rand.IntN(80)) * time.Millisecond)
		killed := -process.Process.Pid
		if round%2 == 0 {
			killed = process.Process.Pid
		}
		if err := syscall.Kill(killed, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		_ = process.Wait()
		lines = append(lines, accepted(output.String())...)
	}

	mustWrite(t, store, "the next one", "sample/project.md", "---\nlanguage:\n---\n")

	if len(lines) == 0 {
		t.Fatal("no write was accepted before its process was killed")
	}
	checkHolds(t, root, lines)
}

func TestTheLockOfAGitThatIsStillRunningIsLeftToIt(t *testing.T) {
	store, root := sample(t)
	done := filepath.Join(t.TempDir(), "done")
	editor := filepath.Join(t.TempDir(), "editor")
	script := "#!/bin/sh\nwhile [ ! -e " + done + " ]; do sleep 0.02; done\necho by a person > \"$1\"\n"
	if err := os.WriteFile(editor, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	byHand(t, root, "sample/it01/notes.md", "mine")
	gittest.Git(t, root, "add", "--all")
	person := exec.Command("git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--all")
	person.Dir, person.Env = root, append(os.Environ(), "GIT_EDITOR="+editor)
	if err := person.Start(); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, ".git", "index.lock")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(lock); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal("the commit of the person never took its lock")
		}
	}
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, then, then); err != nil {
		t.Fatal(err)
	}
	gitstore.WaitForGitOnly(t, 100*time.Millisecond)

	refused := write(store, "change", story, before+"more\n")
	_, left := os.Stat(lock)
	if err := errors.Join(os.WriteFile(done, nil, 0o600), person.Wait()); err != nil {
		t.Fatal(err)
	}
	after := write(store, "change", story, before+"more\n")

	if refused == nil || !strings.Contains(refused.Error(), "another git is at work in "+root) || left != nil {
		t.Errorf("Write() while the person commits error = %v and the lock %v, want it refused and the lock left", refused, left)
	}
	if after != nil {
		t.Errorf("Write() after the person finished error = %v", after)
	}
	checkCommits(t, root, "change M "+story, "by a person A sample/it01/notes.md")
}
