// Package program finds and calls the programs that xp depends on.
package program

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

// PreCommit is called only for who accepted the hooks of the records, which is when its path is confirmed.
const PreCommit = "pre-commit"

// Names answers the programs that xp calls. On Windows a snapshot of the system says which gits run, so there is no ps
// to ask the person about.
func Names() []string {
	if system.Windows() {
		return []string{"git", PreCommit}
	}
	return []string{"git", "ps", PreCommit}
}

// Choice is what the person confirmed: the path of each program, and the ones that were found besides them
// and are not to be asked about again.
type Choice struct {
	Kept     map[string]string
	Declined []string
}

type State int

const (
	InUse State = iota
	// Another is in use as it was confirmed, while the PATH finds another.
	Another
	// Gone was confirmed and is no longer there, while the PATH finds another.
	Gone
	// Waiting was found through an entry of the PATH that is not a whole path, so it depends on the folder where xp runs.
	Waiting
	Missing
)

// Finding is what there is of a program now.
type Finding struct {
	Name  string
	State State
	// Kept is the path that was confirmed, and Found the one that the PATH finds; either may be empty.
	Kept, Found string
	// Through says by which entry of the PATH it was found, when that entry is not a whole path, and is empty otherwise.
	Through string
}

// What was found holds only for the choice and the PATH it was found with.
type (
	search struct{ name, path string }
	known  struct {
		choice   Choice
		findings sync.Map
	}
)

var current atomic.Pointer[known]

func init() { Use(Choice{}) }

// Use makes the next calls follow the choice, and look at the PATH again.
func Use(choice Choice) { current.Store(&known{choice: choice}) }

// Command calls a program by its full path, which is looked for once in a run. What stops it from being called
// is the error of running the command.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	finding := Find(name)
	// On Windows, where it lets xp have a job, what this command starts then ends with xp, killed or not.
	tree.EndWithXP()
	cmd := withNoWindow(exec.CommandContext(ctx, finding.path(), args...))
	if err := finding.Err(); err != nil {
		cmd.Err = err
	}
	return cmd
}

// A failure is not kept, because a server goes on running while the person installs what was missing.
func Find(name string) Finding {
	now, wanted := current.Load(), search{name, os.Getenv("PATH")}
	if finding, done := now.findings.Load(wanted); done {
		return finding.(Finding)
	}
	finding := now.choice.look(name)
	if finding.Err() == nil {
		now.findings.Store(wanted, finding)
	}
	return finding
}

// alsoNoticed answers, each time the notices are asked for, what the program that uses this package has to add to them.
var alsoNoticed atomic.Pointer[func() []string]

// NoticeAlso makes the notices say also what notices answers when they are asked for.
func NoticeAlso(notices func() []string) { alsoNoticed.Store(&notices) }

// Notices say, of the programs called so far, which of them the PATH finds elsewhere, whether the binary of
// this run became another build, and what NoticeAlso added.
func Notices() []string {
	var notices []string
	if also := alsoNoticed.Load(); also != nil {
		notices = append(notices, (*also)()...)
	}
	if running := watched.Load(); running != nil {
		if replaced := running.notice(); replaced != "" {
			notices = append(notices, replaced)
		}
	}
	current.Load().findings.Range(func(_, value any) bool {
		if finding := value.(Finding); finding.State == Another {
			notices = append(notices, fmt.Sprintf("the PATH finds %s at %s, and xp goes on with %s, which was confirmed; "+
				"with the yes of the person, use the other with: %s; or keep this one, with no more notices, with: %s",
				finding.Name, finding.Where(), finding.Kept, howToConfirm(finding.Name, finding.Found), howToConfirm(finding.Name, finding.Kept)))
		}
		return true
	})
	slices.Sort(notices)
	return notices
}

// inPath answers the first file that a folder named in the PATH has for the program, and the entry that names it. By
// its name alone, Windows looks first in the folder where a program runs, which the PATH does not name, and go
// answers that file as it answers one of a relative entry: xp would offer the person, as their git, one that a
// repository carries. So each folder of the PATH is asked with the program in it, which is how go looks in no other
// place, and the path is joined as go joins it, so that it is the one that is kept and compared.
func inPath(name string) (found, entry string) {
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		folder := entry
		if folder == "" {
			// An empty entry names no folder on Windows, and the one where xp runs on the other systems.
			if runtime.GOOS == "windows" {
				continue
			}
			folder = "."
		}
		path := filepath.Join(folder, name)
		if filepath.Base(path) == path {
			// In the folder where xp runs, the name is alone again: it stays a path of that folder, and relative.
			path = "." + string(filepath.Separator) + path
		}
		if found, err := exec.LookPath(path); err == nil {
			return found, entry
		}
	}
	return "", ""
}

// LookPath is for a program that the person names and does not confirm. It takes the place of the one of os/exec, which
// on Windows refuses a program of the PATH when the folder where xp runs has another of that name.
func LookPath(name string) (string, error) {
	if filepath.Base(name) != name {
		return exec.LookPath(name)
	}
	found, _ := inPath(name)
	if found == "" {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	if !filepath.IsAbs(found) {
		return "", &exec.Error{Name: name, Err: exec.ErrDot}
	}
	return found, nil
}

// through is for a person who may not know that what such an entry finds depends on the folder where xp runs.
func through(entry, folder string) string {
	named := `the entry "` + entry + `" of the PATH`
	if entry == "" {
		named = `an empty entry of the PATH, a ":" with nothing before or after it`
	}
	return "through " + named + ", which is not a whole path: here it means " + folder + ", and in another folder it may find another program"
}

// Where is what the person is shown of the program that the PATH finds, before they confirm it.
func (f Finding) Where() string {
	if f.Through == "" {
		return f.Found
	}
	return f.Found + " (" + f.Through + ")"
}

func (c Choice) look(name string) Finding {
	finding := Finding{Name: name, Kept: c.Kept[name]}
	found, entry := inPath(name)
	if found != "" && !filepath.IsAbs(found) {
		found, _ = filepath.Abs(found)
		finding.Through = through(entry, filepath.Dir(found))
	}
	finding.Found = found
	_, keptErr := exec.LookPath(finding.Kept)
	switch {
	case found == "" && (finding.Kept == "" || keptErr != nil):
		finding.State = Missing
	case finding.Kept == "" && finding.Through != "":
		finding.State = Waiting
	case finding.Kept == "":
		finding.State = InUse
	case keptErr != nil:
		finding.State = Gone
	case found != "" && !Same(finding.Kept, found) && !slices.Contains(c.Declined, found):
		finding.State = Another
	}
	return finding
}

// Same is also true of one file with two paths, as /bin/git and /usr/bin/git where /bin is a link.
func Same(a, b string) bool {
	first, errOfFirst := os.Stat(a)
	second, errOfSecond := os.Stat(b)
	return a == b || errOfFirst == nil && errOfSecond == nil && os.SameFile(first, second)
}

func (f Finding) path() string {
	switch {
	case f.Err() != nil:
		return ""
	case f.Kept != "":
		return f.Kept
	}
	return f.Found
}

// Unusable says why a program is not called, and what to do.
type Unusable struct {
	says  string
	cause error
}

func (u Unusable) Error() string { return u.says }
func (u Unusable) Unwrap() error { return u.cause }

func (f Finding) Err() error {
	switch {
	case f.State == Gone:
		return Unusable{fmt.Sprintf("%s, and the PATH finds %s; with the yes of the person, use it with: %s",
			f.lost(), f.Where(), howToConfirm(f.Name, f.Found)), exec.ErrNotFound}
	case f.State == Waiting:
		return Unusable{fmt.Sprintf("%s was found at %s, so it waits for a confirmation; "+
			"with the yes of the person, use it with: %s", f.Name, f.Where(), howToConfirm(f.Name, f.Found)), exec.ErrDot}
	case f.State == Missing && f.Kept != "":
		return Unusable{fmt.Sprintf("%s, and the PATH finds no other; install it again, or, with the yes of the person, give another with: xp edit settings --program %s=<path>",
			f.lost(), f.Name), exec.ErrNotFound}
	case f.State == Missing:
		return &exec.Error{Name: f.Name, Err: exec.ErrNotFound}
	}
	return nil
}

func (f Finding) lost() string {
	return fmt.Sprintf("%s was confirmed at %s, which is gone or cannot be executed", f.Name, f.Kept)
}

func howToConfirm(name, path string) string { return "xp edit settings " + Flag(name, path) }

// Flag is written as a shell takes it.
func Flag(name, path string) string { return "--program " + shell.Word(name+"="+path) }

// Full answers the whole path of a program that the person gave, which may be anywhere as long as it can be
// executed.
func Full(name, given string) (string, error) {
	if !slices.Contains(Names(), name) {
		return "", fmt.Errorf("xp does not use a program %q; give one of %s", name, strings.Join(Names(), ", "))
	}
	if given == "" {
		return "", errors.New("the path of " + name + " is empty; give the whole path")
	}
	if home, err := userhome.Folder(); err == nil {
		if path, fromHome := userhome.Within(home, given); fromHome {
			given = path
		}
	}
	path, err := filepath.Abs(given)
	if err != nil {
		return "", err
	}
	if _, err := exec.LookPath(path); err != nil {
		// What is around the reason repeats the path.
		for inside := errors.Unwrap(err); inside != nil; inside = errors.Unwrap(err) {
			err = inside
		}
		return "", fmt.Errorf("%s cannot be %s: %w", path, name, err)
	}
	return path, nil
}
