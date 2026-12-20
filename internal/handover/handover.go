// Package handover finds what only the person can do for xp to be used, by reading where the assistants and mise
// keep their configuration. It never writes there, and never runs them.
package handover

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// State is what xp could tell of a step.
type State string

const (
	Missing State = "missing"
	Unknown State = "unknown"
	// Disabled is of a server that runs this program and that the person turned off.
	Disabled State = "disabled"
)

// Step is one thing that only the person can do, with what to paste to do it.
type Step struct {
	What    string `json:"what"`
	State   State  `json:"state"`
	Command string `json:"command"`
	// Why says what kept xp from telling whether it is done.
	Why string `json:"why,omitempty"`
}

// Machine is where this run looks.
type Machine struct {
	Home string
	// CodexHome is the CODEX_HOME of the person, empty when it is not set.
	CodexHome string
	// Repository is the root of the repository of code, empty outside one.
	Repository string
	// Name is the name the program was started by, which also names its server.
	Name string
	// Command starts the program: its name, or its full path when the PATH does not find it by that name.
	Command string
	InPath  func(program string) bool
}

// Steps answers what is left for the person, leaving out what is done and the assistants that are not installed.
func (m Machine) Steps() []Step {
	var steps []Step
	steps = append(steps, m.claudeCode()...)
	if step, left := m.codex(); left {
		steps = append(steps, step)
	}
	if step, left := m.mise(); left {
		steps = append(steps, step)
	}
	return steps
}

func exists(file string) bool {
	_, err := os.Lstat(file)
	return !errors.Is(err, fs.ErrNotExist)
}

// readFile leaves into empty when there is no file.
func readFile(file string, into any, decode func([]byte, any) error) error {
	content, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = decode(content, into)
	}
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", file, err)
	}
	return nil
}

// unknownWhen makes the step unknown with the first failure to read a place where it could be done.
func (s Step) unknownWhen(failures ...error) Step {
	for _, failure := range failures {
		if failure != nil {
			s.State, s.Why = Unknown, failure.Error()
			return s
		}
	}
	return s
}

// runs answers whether the command starts the server of this program, by its name or by any path to it.
func (m Machine) runs(command string, args []string) bool {
	return filepath.Base(command) == m.Name && len(args) > 0 && args[0] == "mcp"
}

// plain is what a POSIX shell takes as one word as it is.
var plain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// quoted makes word one word for a POSIX shell, so that the line to paste runs what it says.
func quoted(word string) string {
	if plain.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// samePath answers whether two paths name the same folder, through links and with a slash at the end.
func samePath(one, other string) bool {
	return resolved(one) == resolved(other)
}

func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

// projectIn answers what a file of the person keeps of the repository, by its path; of two keys for it, the one written
// as it is comes first, and then the first in order, so that the answer does not change from one run to another.
func projectIn[P any](projects map[string]P, repository string) P {
	var none P
	if repository == "" {
		return none
	}
	if project, found := projects[repository]; found {
		return project
	}
	for _, path := range slices.Sorted(maps.Keys(projects)) {
		if samePath(path, repository) {
			return projects[path]
		}
	}
	return none
}

// RepositoryOf answers the root of the repository of code that holds folder, or nothing outside one.
func RepositoryOf(folder string) string {
	for {
		if exists(filepath.Join(folder, ".git")) {
			return folder
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return ""
		}
		folder = parent
	}
}
