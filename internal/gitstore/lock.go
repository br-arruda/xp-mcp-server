package gitstore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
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

// process is a program that runs, as the system lists it, and not more: xp never reads the memory of another process.
type process struct {
	name       string
	id, parent uint32
}

// processes is a variable so that a test on any system says what runs.
var processes = runningProcesses

// saysWhereAGitWorks is a variable so that a test on Linux sees what a person on macOS gets. Windows says it only to who
// reads the memory of the git, which xp never does, and ps does not say it.
var saysWhereAGitWorks = func() bool {
	_, err := os.Stat("/proc/self/stat")
	return err == nil && !system.Windows()
}

// GiveUpOnTheLockAfter has a write wait no longer than the limit for the lock of the records, until the function it
// answers is called; only tests call it, and never two at once.
func GiveUpOnTheLockAfter(limit time.Duration) (restore func()) {
	usual := lockLimit
	lockLimit = limit
	return func() { lockLimit = usual }
}

// takeAlone signs the lock, for who waits for it.
func (s Store) takeAlone(file string) (*os.File, error) {
	if err := os.MkdirAll(s.git(), 0o700); err != nil {
		return nil, inuse.Refused(s.git(), err)
	}
	held, err := s.takeLock(file, os.O_RDWR|os.O_CREATE, lock.Alone)
	if err != nil {
		return nil, inuse.Refused(s.git(file), err)
	}
	s.sign(held)
	return held, nil
}

func letGo(held *os.File) error {
	_ = held.Truncate(0)
	return held.Close()
}

// The locks are taken in one order, so that no two commands wait for each other: the one of the network, the one of a
// project and the one of the records. The system frees a lock when the last process that holds the file ends, killed or
// not.
func (s Store) takeLock(name string, flags int, mode lock.Mode) (*os.File, error) {
	file, err := os.OpenFile(s.git(name), flags, 0o600)
	if err != nil {
		return nil, err
	}
	turn := s.turn
	if turn == nil {
		turn = newAllowance(s.met.limit(s.root))
	}
	left, stop := turn.spend()
	defer stop()
	for ; ; time.Sleep(retryTime) {
		isLast := left.Err() != nil
		var held Held
		// Before the last try, so that nobody is told of one that ended and let the lock go.
		if isLast {
			held = s.heldAfter(name, turn.limit)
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
			gits, _, err := s.gitsAtWork()
			if err != nil {
				return err
			}
			runs = len(gits) > 0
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
	// The person is told which git to end or wait for, so one that ended since the last look leaves a lock of nobody.
	gits, running, err := s.gitsAtWork()
	if err != nil {
		return err
	}
	held, knowsWhere := strings.Join(locks, ", "), saysWhereAGitWorks()
	if len(gits) == 0 {
		// A lock that was just taken may be of a git that began since the list was made, or of one of another user, of
		// which Linux hides where it works.
		if !system.Windows() && slices.ContainsFunc(locks, isRecent) {
			return fmt.Errorf("another git, which xp does not find among the programs that run, was just at work in %s and "+
				"holds %s, so nothing was changed; try again once it ends", s.root, held)
		}
		return removeAll(locks)
	}
	var each []string
	for _, git := range gits {
		each = append(each, fmt.Sprintf("%s (process %d), started by %s", git.name, git.id, starterOf(git, running)))
	}
	named := strings.Join(each, "; ")
	const wayOut = "let it finish, such as a commit that waits in an editor, or end it, and try again"
	if knowsWhere {
		return fmt.Errorf("another git is at work in %s and holds %s, so nothing was changed: %s. To go on, %s", s.root, held, named, wayOut)
	}
	return fmt.Errorf("another git may be at work in %s, which holds %s, so nothing was changed; xp does not look where "+
		"a git works, and these run now: %s. If one of them works in these records, %s", s.root, held, named, wayOut)
}

// Who started a git tells the person which one it is: the one of an editor, of a terminal, or one left by a command
// that was killed. Windows keeps the number of who started a process, and may give it to another process later; the
// others give a process whose starter ended to the first one, which may also have started it, as in a container.
func starterOf(started process, running []process) string {
	at := slices.IndexFunc(running, func(one process) bool { return one.id == started.parent })
	if at < 0 {
		return fmt.Sprintf("process %d, which no longer runs", started.parent)
	}
	starter := fmt.Sprintf("%s (process %d)", running[at].name, started.parent)
	if started.parent == 1 && !system.Windows() {
		return "a process that no longer runs, or by " + starter
	}
	return starter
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
			return inuse.Refused(path, err)
		}
	}
	return nil
}

// gitsAtWork answers the gits that work in the repository, or all that run where the system does not say where one works,
// and all the processes, which say who started them.
func (s Store) gitsAtWork() (gits, running []process, err error) {
	running, err = processes()
	if unusable, isUnusable := errors.AsType[program.Unusable](err); isUnusable {
		return nil, nil, unusable
	}
	if err != nil {
		return nil, nil, fmt.Errorf("xp could not list the programs that run, to know whether a git is at work: %w", err)
	}
	root := s.root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	knowsWhere := saysWhereAGitWorks()
	for _, one := range running {
		if system.ProgramName(one.name) == "git" && (!knowsWhere || worksIn(one, root)) {
			gits = append(gits, one)
		}
	}
	return gits, running, nil
}

// The variables of a git would say it too, as GIT_DIR, but they are in its memory and may hold a secret.
func worksIn(git process, root string) bool {
	at := filepath.Join("/proc", fmt.Sprint(git.id))
	folder, _ := os.Readlink(filepath.Join(at, "cwd"))
	arguments, _ := os.ReadFile(filepath.Join(at, "cmdline"))
	// The hooks of another project, which run meanwhile, look at a repository apart that is inside this one.
	checks := filepath.Join(root, ".git", checkFolder)
	isInside := folder == root || strings.HasPrefix(folder, root+"/") && !strings.HasPrefix(folder, checks)
	return isInside || names(bytes.ReplaceAll(arguments, []byte(checks), nil), root)
}

// names tells whether the text has the path of the folder, and not only as a part of the path of another. Any letter that
// is not usual in a name ends a path, since a git that is missed would lose its lock.
func names(text []byte, folder string) bool {
	for {
		at := bytes.Index(text, []byte(folder))
		if at < 0 {
			return false
		}
		end := at + len(folder)
		if (at == 0 || !isOfAName(text[at-1])) && (end == len(text) || !isOfAName(text[end])) {
			return true
		}
		text = text[end:]
	}
}

func isOfAName(letter byte) bool {
	return letter >= 0x80 || letter >= '0' && letter <= '9' || letter|0x20 >= 'a' && letter|0x20 <= 'z' || strings.IndexByte("-_.+~@%#", letter) >= 0
}
