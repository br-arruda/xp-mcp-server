package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

// What a configuration, the one of the repository included, could use to change a record or to stop a
// commit.
var neutral = []string{
	"-c", "commit.gpgSign=false",
	"-c", "core.hooksPath=" + os.DevNull,
	"-c", "core.autocrlf=false",
	"-c", "core.attributesFile=" + os.DevNull,
	"-c", "core.excludesFile=" + os.DevNull,
	"-c", "core.fsmonitor=false",
}

// onMacOS is a variable so that a test on another system can see what git is told there.
var onMacOS = runtime.GOOS == "darwin"

// waitingForTheDisk has what xp says that was recorded be on the disk. On macOS alone git does not wait for it unless
// it is told how. The other way that waits, batch, is as safe only on some file systems, and the person chooses where
// the records are.
func waitingForTheDisk() []string {
	settings := []string{"-c", "core.fsync=committed,reference"}
	if onMacOS {
		settings = append(settings, "-c", "core.fsyncMethod=fsync")
	}
	return settings
}

// waitingForNoDisk is for a repository that is thrown away. The git of Windows waits for each object all the same, unless
// an older setting says no too, of which the git of the other systems warns.
func waitingForNoDisk() []string {
	settings := []string{"-c", "core.fsync=none"}
	if runtime.GOOS == "windows" {
		settings = append(settings, "-c", "core.fsyncObjectFiles=false")
	}
	return settings
}

// The cleaning that a commit starts by itself goes on after it, and would hold the lock of xp.
var withoutCleaning = append(slices.Clone(neutral), "-c", "gc.auto=0", "-c", "maintenance.auto=false")

type gitFailure struct {
	command, message string
	// What it answered before it failed, and with which code: a merge with conflicts is one.
	output string
	code   int
}

func (f gitFailure) Error() string { return "git " + f.command + " failed: " + f.message }

// Explain says in words what a person has to do when git could not even start.
func Explain(err error) error {
	if unusable, isUnusable := errors.AsType[program.Unusable](err); isUnusable {
		return unusable
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("git is not installed, or is not in the PATH; xp keeps the records in a git repository, so install git and try again")
	}
	return fmt.Errorf("running git: %w", err)
}

// A program started from a git hook inherits GIT_DIR and GIT_INDEX_FILE, which win over the
// repository git was told to use.
func inherited(except string) []string {
	return slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GIT_") && (except == "" || !strings.HasPrefix(v, except))
	})
}

// Nor does a configuration of the person, or of the host, change a record.
var withNoConfiguration = []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1"}

func environment(more ...string) []string {
	return append(append(append(inherited(""), withNoConfiguration...),
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LITERAL_PATHSPECS=1",
		"GIT_AUTHOR_NAME=xp", "GIT_AUTHOR_EMAIL=xp@localhost",
		"GIT_COMMITTER_NAME=xp", "GIT_COMMITTER_EMAIL=xp@localhost"), more...)
}

// initialize answers whether there was no repository.
func (s Store) initialize() (created bool, err error) {
	for _, part := range []string{"HEAD", "refs", "objects/info"} {
		if _, err := os.Stat(s.git(part)); err != nil {
			cmd := program.Command(context.Background(), "git", "init", "--quiet", "--template=", "--initial-branch=main", s.root)
			cmd.Env = environment()
			_, err := runCommand(cmd, "init")
			return part == "HEAD", err
		}
	}
	return false, nil
}

func (w writer) setOrigin() error {
	if w.remote == "" {
		return nil
	}
	const address = "remote.origin.url"
	// The default makes a missing one an empty answer, and not a failure.
	now, err := w.run(nil, "config", "--local", "--default=", "--get", address)
	if err != nil || now == w.remote+"\n" {
		return err
	}
	if _, err := w.run(nil, "config", "--local", "--replace-all", address, w.remote); err != nil {
		return err
	}
	if now != "\n" {
		return w.forgetRemote()
	}
	_, err = w.run(nil, "config", "--local", "--replace-all", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	return err
}

// What was received from another address says nothing about this one.
func (w writer) forgetRemote() error {
	refs, err := w.run(nil, "for-each-ref", "--format=delete %(refname)", "refs/remotes/origin", knownRefs)
	if err != nil {
		return err
	}
	if _, err := w.run([]byte(refs), "update-ref", "--no-deref", "--stdin"); err != nil {
		return err
	}
	return os.RemoveAll(w.git(stateFile))
}

func (w writer) run(stdin []byte, args ...string) (string, error) {
	return w.runWith(nil, stdin, args...)
}

// What git only reads with leaves the repository as it was seen.
var onlyReads = []string{"status", "diff", "for-each-ref", "rev-parse", "rev-list", "ls-files", "ls-tree", "cat-file", "merge-base"}

func (w writer) runWith(variables []string, stdin []byte, args ...string) (string, error) {
	if !slices.Contains(onlyReads, args[0]) {
		w.lookAgain()
	}
	disk := waitingForTheDisk()
	if w.isThrownAway {
		disk = waitingForNoDisk()
	}
	cmd := program.Command(context.Background(), "git", slices.Concat(withoutCleaning, disk, args)...)
	root := w.root
	if w.takesFrom != "" && slices.Contains([]string{"add", "commit", "hash-object"}, args[0]) {
		root = w.takesFrom
	}
	cmd.Dir = filepath.Join(root, w.folder)
	cmd.Env = environment(append(variables, "GIT_DIR="+w.git(), "GIT_WORK_TREE="+root)...)
	cmd.Stdin = bytes.NewReader(stdin)
	tree.HandLock(cmd, w.lock)
	return runCommand(cmd, args[0])
}

// ask answers what git said without the end of its line, and nothing when git has no such thing.
func (w writer) ask(args ...string) (string, error) {
	answer, err := w.run(nil, args...)
	if failure, failed := errors.AsType[gitFailure](err); failed && failure.code == 1 && failure.message == "" {
		return "", nil
	}
	return strings.TrimSuffix(answer, "\n"), err
}

// clean lets git decide, as it does after the commits of a person, and go on by itself. It is for
// after the lock was given back, and what fails in it is no failure of a write.
func (s Store) clean() {
	// Each start of git costs a person tens of milliseconds on Windows, and git would most often do nothing.
	if !wouldClean(s.git()) {
		return
	}
	cmd := program.Command(context.Background(), "git", slices.Concat(neutral, waitingForTheDisk(), []string{"-c", "gc.autoDetach=true", "gc", "--auto", "--quiet"})...)
	cmd.Dir, cmd.Env = s.root, environment("GIT_DIR="+s.git())
	_ = cmd.Run()
}

// The limits of git when nothing sets them: gc.auto, which git checks against the loose objects in objects/17 times
// 256, and gc.autoPackLimit.
const (
	looseLimit = (6700 + 255) / 256
	packLimit  = 50
)

// A setting may change the limits only in the configuration of the repository: xp gives git no other.
var settingOfCleaning = regexp.MustCompile(`(?im)^\s*\[\s*(gc|include|includeif)\b`)

// wouldClean answers whether git gc --auto could find work, as git itself counts it; with a setting that may change its
// limits, git decides.
func wouldClean(git string) bool {
	config, err := os.ReadFile(filepath.Join(git, "config"))
	if _, worktree := os.Stat(filepath.Join(git, "config.worktree")); err != nil || worktree == nil || settingOfCleaning.Match(config) {
		return true
	}
	loose, _ := os.ReadDir(filepath.Join(git, "objects", "17"))
	count := 0
	for _, entry := range loose {
		if isObjectName(entry.Name()) {
			count++
		}
	}
	packs, _ := filepath.Glob(filepath.Join(git, "objects", "pack", "*.pack"))
	unkept := 0
	for _, pack := range packs {
		if _, err := os.Stat(strings.TrimSuffix(pack, ".pack") + ".keep"); err != nil {
			unkept++
		}
	}
	return count > looseLimit || unkept > packLimit
}

// The rest of the name of an object of SHA-1 or of SHA-256, in small letters, as git counts it.
func isObjectName(name string) bool {
	return (len(name) == 38 || len(name) == 62) && strings.Trim(name, "0123456789abcdef") == ""
}

func (w writer) runOn(paths []string, args ...string) error {
	_, err := w.run([]byte(strings.Join(paths, "\x00")), append(args, "--pathspec-from-file=-", "--pathspec-file-nul")...)
	return err
}

func runCommand(cmd *exec.Cmd, name string) (string, error) {
	return runUnder(tree.NoLimit, cmd, name)
}

func runUnder(limit tree.Limit, cmd *exec.Cmd, name string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := tree.Run(cmd, limit)
	if exit, failed := errors.AsType[*exec.ExitError](err); failed {
		return "", gitFailure{
			command: name, message: strings.TrimSpace(stderr.String() + stdout.String()), output: stdout.String(), code: exit.ExitCode(),
		}
	}
	if err != nil {
		// A program that git left behind may hold its output open after git ended well, and what git said is whole.
		return stdout.String(), Explain(err)
	}
	return stdout.String(), nil
}

// Git has no exit code for "another git was faster".
func lostRace(err error) bool {
	failure, failed := errors.AsType[gitFailure](err)
	return failed && (strings.Contains(failure.message, "cannot lock ref") || strings.Contains(failure.message, ".lock': File exists"))
}
