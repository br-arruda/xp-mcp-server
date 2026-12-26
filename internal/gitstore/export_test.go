package gitstore

import (
	"io/fs"
	"maps"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// A loaded machine stretches what every limit that a person meets counts: the limits of git and of the lock count
// all the time under them, and those of the remote and of the hooks only the time of the remote and of the hooks,
// which are slower then too. A test of another behaviour waits as long as waitUntil does, so that only a hang fails
// it; a test of a limit sets its own. What waits for the lock still waits as long as the wait for another git and
// the hooks together, and no longer, as with the limits of a person.
func TestMain(m *testing.M) {
	networkLimit, syncLimit, slow = time.Minute, time.Minute, time.Minute
	hooksLimit, gitLimit, lockLimit, readLimit = time.Minute, time.Minute, 2*time.Minute, 2*time.Minute
	os.Exit(standin.Main(m))
}

func WaitForGitOnly(t *testing.T, limit time.Duration) {
	usual := gitLimit
	gitLimit = limit
	t.Cleanup(func() { gitLimit = usual })
}

func set[T any](t *testing.T, variable *T, value T) {
	usual := *variable
	*variable = value
	t.Cleanup(func() { *variable = usual })
}

// FetchAlways makes every fetch an old one.
func FetchAlways(t *testing.T) { set(t, &recent, 0) }

func WaitForALockOnly(t *testing.T, limit time.Duration) { t.Cleanup(GiveUpOnTheLockAfter(limit)) }

// ReadAfter is how long what only reads waits for the lock.
func ReadAfter(t *testing.T, limit time.Duration) { set(t, &readLimit, limit) }

func NetworkTakesOnly(t *testing.T, limit time.Duration) {
	set(t, &networkLimit, limit)
	set(t, &syncLimit, limit)
	set(t, &slow, limit)
}

// SlowAfter is how long the remote has to make somebody wait for the next commands to pause.
func SlowAfter(t *testing.T, limit time.Duration) { set(t, &slow, limit) }

func FetchRecently(t *testing.T) { set(t, &recent, time.Minute) }

func HooksTakeOnly(t *testing.T, milliseconds int) {
	set(t, &hooksLimit, time.Duration(milliseconds)*time.Millisecond)
}

// ModelsUpTo has this xp write the records up to a model that is later than its own.
func ModelsUpTo(t *testing.T, version int) { set(t, &lastModel, version) }

// OnMacOS has xp start git as it does on macOS, or as it does elsewhere.
func OnMacOS(t *testing.T, is bool) { set(t, &onMacOS, is) }

// WhereAGitWorksIsNotSaid has xp learn of the processes no more than macOS and Windows say.
func WhereAGitWorksIsNotSaid(t *testing.T) {
	set(t, &saysWhereAGitWorks, func() bool { return false })
}

// RunningAre has xp find, where it asks the system, the processes of the numbers with the names.
func RunningAre(t *testing.T, running map[uint32]string) {
	set(t, &processes, func() ([]process, error) {
		var listed []process
		for _, id := range slices.Sorted(maps.Keys(running)) {
			listed = append(listed, process{name: running[id], id: id})
		}
		return listed, nil
	})
}

// StartedBy has xp find, for each process of a number, the number of the one that started it.
func StartedBy(t *testing.T, parents map[uint32]uint32) {
	listed := processes
	set(t, &processes, func() ([]process, error) {
		running, err := listed()
		for n := range running {
			running[n].parent = parents[running[n].id]
		}
		return running, err
	})
}

// RunningUntilAsked has xp find a git with the number and the name among the processes the first times it asks the
// system, and no process after.
func RunningUntilAsked(t *testing.T, id uint32, name string, times int) {
	asked := 0
	set(t, &processes, func() ([]process, error) {
		asked++
		if asked > times {
			return nil, nil
		}
		return []process{{name: name, id: id}}, nil
	})
}

// DenyTheNextLook has the next look at a file, before xp replaces or removes it, fail as on Windows while another
// program does not let it be read, and tells whether it did.
func DenyTheNextLook(t *testing.T, file string) (denied func() bool) {
	isDenied, usual := false, lookAgain
	set(t, &lookAgain, func(name string) ([]byte, error) {
		if name == file && !isDenied {
			isDenied = true
			return nil, &fs.PathError{Op: "open", Path: name, Err: syscall.Errno(32)}
		}
		return usual(name)
	})
	return func() bool { return isDenied }
}

// Names tells whether what a process was started with names the folder.
func Names(text, folder string) bool { return names([]byte(text), folder) }
