package tree_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

const (
	chainLength = "TREE_TEST_CHAIN"
	whenAsked   = "TREE_TEST_WHEN_ASKED"
	lockOfXP    = "TREE_TEST_LOCK_OF_XP"
	up          = "up "
)

// Each process of a chain starts the next one and waits for it, as git does with its sh and its ssh; the last one
// hangs, as a connection that never answers.
func TestChainProcess(t *testing.T) {
	left, err := strconv.Atoi(os.Getenv(chainLength))
	if err != nil {
		t.Skip("run only by the tests that need another process")
	}
	whenAskedToEnd(os.Getenv(whenAsked))
	fmt.Println(up + strconv.Itoa(os.Getpid()))
	if left <= 1 {
		// The test ends it; left alone, it ends by itself.
		time.Sleep(time.Minute)
		return
	}
	next := chain(context.Background(), left-1)
	next.Stdout = os.Stdout
	_ = next.Run()
}

func chain(ctx context.Context, length int) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestChainProcess$")
	cmd.Env = append(os.Environ(), chainLength+"="+strconv.Itoa(length))
	return cmd
}

// The process stands for an xp at work under its lock, which starts a program with no limit and is killed.
func TestXPProcess(t *testing.T) {
	path := os.Getenv(lockOfXP)
	if path == "" {
		t.Skip("run only by the tests that need another process")
	}
	held, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	// Where the lock is not handed on, nothing else keeps the file from being closed while the process lives.
	defer func() { _ = held.Close() }()
	if err := lock.Take(held, lock.Alone); err != nil {
		t.Fatal(err)
	}
	started := chain(context.Background(), 2)
	started.Stdout = os.Stdout
	tree.HandLock(started, held)
	if err := tree.Run(started, tree.NoLimit); err != nil {
		t.Fatal(err)
	}
}

// killedXP answers what a killed xp leaves: what its program says, and the path of the lock that it held.
func killedXP(t *testing.T) (*heard, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "xp-lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	xp := exec.Command(os.Args[0], "-test.run=^TestXPProcess$")
	xp.Env = append(os.Environ(), lockOfXP+"="+path)
	said := hear(t, xp)
	if err := xp.Start(); err != nil {
		t.Fatal(err)
	}
	said.waitUp(t, 2)
	if err := xp.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = xp.Wait()
	return said, path
}

func tryLock(t *testing.T, path string) error {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	return lock.Try(file, lock.Alone)
}

// waitForTheLock ends when the lock is free: the system frees the one of a process a moment after its end.
func waitForTheLock(t *testing.T, path, when string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		err := tryLock(t, path)
		if err == nil {
			return
		}
		if !errors.Is(err, lock.ErrHeld) || time.Now().After(deadline) {
			t.Fatalf("Try(Alone) %s = %v, want the lock free", when, err)
		}
	}
}

// heard is what the processes of a test say. Each of them holds the place where it is written for as long as it
// lives, so its end is reached only when none is left.
type heard struct {
	lines chan string
	write *os.File
	pids  []int
}

// hear gives the command, and all that it starts, where to say that it is up.
func hear(t *testing.T, cmd *exec.Cmd) *heard {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	said := &heard{lines: make(chan string, 100), write: write}
	cmd.Stdout, cmd.Stderr = write, write
	go func() {
		defer close(said.lines)
		for lines := bufio.NewScanner(read); lines.Scan(); {
			said.lines <- lines.Text()
		}
	}()
	t.Cleanup(func() {
		_ = write.Close()
		for _, pid := range said.pids {
			if left, err := os.FindProcess(pid); err == nil {
				_ = left.Kill()
			}
		}
		_ = read.Close()
	})
	return said
}

// next answers the next line that starts with the prefix, without it.
func (h *heard) next(t *testing.T, prefix string) string {
	t.Helper()
	var others []string
	for limit := time.After(time.Minute); ; {
		select {
		case line, open := <-h.lines:
			if rest, found := strings.CutPrefix(line, prefix); found {
				return rest
			}
			if !open {
				t.Fatalf("the processes ended before one said %q; they said:\n%s", prefix, strings.Join(others, "\n"))
			}
			others = append(others, line)
		case <-limit:
			t.Fatalf("after a minute, no process said %q; they said:\n%s", prefix, strings.Join(others, "\n"))
		}
	}
}

func (h *heard) waitUp(t *testing.T, processes int) {
	t.Helper()
	for range processes {
		pid, err := strconv.Atoi(h.next(t, up))
		if err != nil {
			t.Fatal(err)
		}
		h.pids = append(h.pids, pid)
	}
}

func (h *heard) isLeft(wait time.Duration) bool {
	_ = h.write.Close()
	for limit := time.After(wait); ; {
		select {
		case _, open := <-h.lines:
			if !open {
				return false
			}
		case <-limit:
			return true
		}
	}
}

func (h *heard) checkNothingIsLeft(t *testing.T, when string) {
	t.Helper()
	if h.isLeft(10 * time.Second) {
		t.Errorf("10 seconds after %s, a process of the tree is left", when)
	}
}

func waitFor(t *testing.T, ended <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(time.Minute):
		t.Fatalf("after a minute, %s did not return", what)
		return nil
	}
}

func TestAtTheLimitOfACommandNothingIsLeftOfItsTreeOfThree(t *testing.T) {
	for name, limit := range map[string]tree.Limit{"Kill": tree.Kill, "AskThenKill": tree.AskThenKill} {
		t.Run(name, func(t *testing.T) {
			ctx, reachTheLimit := context.WithCancel(context.Background())
			defer reachTheLimit()
			cmd := chain(ctx, 3)
			said := hear(t, cmd)
			ended := make(chan error, 1)
			go func() { ended <- tree.Run(cmd, limit) }()
			said.waitUp(t, 3)

			reachTheLimit()

			if err := waitFor(t, ended, "the command that was cut"); err == nil {
				t.Error("Run() of a command cut at its limit = nil, want an error")
			}
			said.checkNothingIsLeft(t, "the limit")
		})
	}
}

func TestACommandThatEndsByItselfIsNotCutAndAnswersWhatItSaid(t *testing.T) {
	for name, limit := range map[string]tree.Limit{"NoLimit": tree.NoLimit, "Kill": tree.Kill, "AskThenKill": tree.AskThenKill} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^$")
			var said bytes.Buffer
			cmd.Stdout = &said

			err := tree.Run(cmd, limit)

			if err != nil || !strings.Contains(said.String(), "PASS") {
				t.Errorf("Run() of a command that ends by itself = %v, and it said %q, want no error and PASS", err, said.String())
			}
		})
	}
}

func TestAProgramThatCannotBeStartedIsTheErrorOfTheCommand(t *testing.T) {
	for name, limit := range map[string]tree.Limit{"NoLimit": tree.NoLimit, "Kill": tree.Kill} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.CommandContext(context.Background(), filepath.Join(t.TempDir(), "missing.exe"))

			if err := tree.Run(cmd, limit); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Run() of a program that does not exist = %v, want that it does not exist", err)
			}
		})
	}
}
