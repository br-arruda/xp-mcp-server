package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const (
	lockFile = "xp-lock"

	retryTime = 10 * time.Millisecond
	staleAge  = 2 * time.Second
)

var (
	lockLimit = 30 * time.Second
	readLimit = 2 * time.Second
	gitLimit  = 10 * time.Second
)

// process is a program that runs, as Windows lists it, and not more: xp never reads the memory of another process.
type process struct {
	name       string
	id, parent uint32
}

// processes is a variable so that a test on any system says what runs.
var processes = runningProcesses

// GiveUpOnTheLockAfter has a write wait no longer than the limit for the lock of the records, until the function it
// answers is called; only tests call it, and never two at once.
func GiveUpOnTheLockAfter(limit time.Duration) (restore func()) {
	usual := lockLimit
	lockLimit = limit
	return func() { lockLimit = usual }
}

// The system frees the lock when the last process that holds the file ends, killed or not.
func (s Store) takeLock(flags int, mode lock.Mode) (*os.File, error) {
	file, err := os.OpenFile(s.git(lockFile), flags, 0o600)
	if err != nil {
		return nil, err
	}
	limit := s.met.limit(s.root)
	for deadline := time.Now().Add(limit); ; time.Sleep(retryTime) {
		isLast := !time.Now().Before(deadline)
		var held Held
		// Before the last try, so that nobody is told of one that ended and let the lock go.
		if isLast {
			held = s.heldAfter(limit)
		}
		err := lock.Try(file, mode)
		if err == nil {
			s.met.forget(s.root)
			return file, nil
		}
		if !errors.Is(err, lock.ErrHeld) {
			return nil, errors.Join(err, file.Close())
		}
		if isLast {
			s.met.keep(held)
			return nil, errors.Join(held, file.Close())
		}
	}
}

// waitForGit runs only under the lock of xp, so a lock of git found here is of a git that a person
// is running or of one that was killed. A git that lives is found among the processes; its lock may
// last, as while a commit waits in an editor, and is never taken from it.
func (s Store) waitForGit() error {
	for deadline := time.Now().Add(gitLimit); ; time.Sleep(retryTime) {
		locks, err := s.locksOfGit()
		if err != nil || len(locks) == 0 {
			return err
		}
		runs := slices.ContainsFunc(locks, isRecent)
		if !runs {
			runs, err = gitRuns(s.root)
		}
		if err != nil {
			return err
		}
		if !runs {
			return removeAll(locks)
		}
		if time.Now().After(deadline) {
			return s.gitAtWork(locks)
		}
	}
}

func (s Store) gitAtWork(locks []string) error {
	if !system.Windows() {
		return fmt.Errorf("another git is at work in %s and holds %s, so nothing was changed; finish what it is doing, "+
			"such as a commit that waits in an editor, and try again", s.root, strings.Join(locks, ", "))
	}
	// The person is told which git to end or wait for, so one that ended since the last look leaves a lock of nobody.
	running, err := runningOnWindows()
	if err != nil {
		return err
	}
	gits := gitsAmong(running)
	if len(gits) == 0 {
		return removeAll(locks)
	}
	var named []string
	for _, git := range gits {
		named = append(named, fmt.Sprintf("%s (process %d), started by %s", git.name, git.id, starterOf(git, running)))
	}
	return fmt.Errorf("another git may be at work in %s, which holds %s, so nothing was changed; xp does not look where "+
		"a git works, and these run now: %s. If one of them works in these records, let it finish, such as a commit "+
		"that waits in an editor, or end it, and try again", s.root, strings.Join(locks, ", "), strings.Join(named, "; "))
}

// Who started a git tells the person which one it is: the one of an editor, of a terminal, or one left by a command
// that was killed. Windows keeps the number of who started a process, and may give it to another process later.
func starterOf(started process, running []process) string {
	for _, one := range running {
		if one.id == started.parent {
			return fmt.Sprintf("%s (process %d)", one.name, one.id)
		}
	}
	return fmt.Sprintf("process %d, which no longer runs", started.parent)
}

func (s Store) locksOfGit() ([]string, error) {
	entries, err := os.ReadDir(s.git())
	if err != nil {
		return nil, err
	}
	var locks []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".lock") {
			locks = append(locks, s.git(entry.Name()))
		}
	}
	err = filepath.WalkDir(s.git("refs"), func(path string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".lock") {
			locks = append(locks, path)
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return locks, err
}

func isRecent(path string) bool {
	info, err := os.Stat(path)
	return err == nil && time.Since(info.ModTime()) < staleAge
}

func removeAll(paths []string) error {
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func gitRuns(root string) (bool, error) {
	if !system.Windows() {
		return gitRunsIn(root)
	}
	running, err := runningOnWindows()
	return len(gitsAmong(running)) > 0, err
}

func runningOnWindows() ([]process, error) {
	running, err := processes()
	if err != nil {
		return nil, fmt.Errorf("xp could not list the programs that run, to know whether a git is at work: %w", err)
	}
	return running, nil
}

// Windows says where a git works only to who reads its memory, which xp never does, so any git that runs counts.
func gitsAmong(running []process) []process {
	var gits []process
	for _, one := range running {
		if system.ProgramName(one.name) == "git" {
			gits = append(gits, one)
		}
	}
	return gits
}

// Where /proc does not say the folder a git is in, as on macOS, any git that runs counts.
func gitRunsIn(root string) (bool, error) {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	names, _ := filepath.Glob("/proc/[0-9]*/comm")
	if len(names) == 0 {
		running, err := program.Command(context.Background(), "ps", "-A", "-o", "comm=").Output()
		if unusable, isUnusable := errors.AsType[program.Unusable](err); isUnusable {
			return false, unusable
		}
		return err != nil || slices.ContainsFunc(strings.Fields(string(running)), func(name string) bool { return filepath.Base(name) == "git" }), nil
	}
	return slices.ContainsFunc(names, func(name string) bool {
		command, err := os.ReadFile(name)
		return err == nil && strings.TrimSpace(string(command)) == "git" && mentions(filepath.Dir(name), root)
	}), nil
}

func mentions(process, root string) bool {
	folder, _ := os.Readlink(filepath.Join(process, "cwd"))
	arguments, _ := os.ReadFile(filepath.Join(process, "cmdline"))
	variables, _ := os.ReadFile(filepath.Join(process, "environ"))
	return folder == root || strings.HasPrefix(folder, root+"/") ||
		bytes.Contains(arguments, []byte(root)) || bytes.Contains(variables, []byte(root))
}
