// Package handover finds what only the person can do for xp to be used, by reading where the assistants and mise
// keep their configuration. It never writes there, and never runs them.
package handover

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// State is what xp could tell of a step.
type State string

const (
	Missing State = "missing"
	Unknown State = "unknown"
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
	if step, left := m.claudeCode(); left {
		steps = append(steps, step)
	}
	if step, left := m.codex(); left {
		steps = append(steps, step)
	}
	if step, left := m.mise(); left {
		steps = append(steps, step)
	}
	return steps
}

func (m Machine) claudeCode() (Step, bool) {
	file := filepath.Join(m.Home, ".claude.json")
	if !exists(file) && !m.InPath("claude") {
		return Step{}, false
	}
	step := Step{What: "register " + m.Name + " in Claude Code", State: Missing,
		Command: "claude mcp add --scope user " + m.Name + " -- " + m.Command + " mcp"}
	var ofThePerson struct {
		Servers  map[string]json.RawMessage `json:"mcpServers"`
		Projects map[string]struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	var ofTheProject struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	failures := []error{readFile(file, &ofThePerson, json.Unmarshal)}
	if m.Repository != "" {
		failures = append(failures, readFile(filepath.Join(m.Repository, ".mcp.json"), &ofTheProject, json.Unmarshal))
	}
	if m.anyRuns(ofThePerson.Servers) || m.anyRuns(ofThePerson.Projects[m.Repository].Servers) || m.anyRuns(ofTheProject.Servers) {
		return Step{}, false
	}
	return step.unknownWhen(failures...), true
}

// agentsOfXP is the folder of the home of Codex that xp writes itself, which does not say that Codex is installed.
const agentsOfXP = "agents"

func (m Machine) codex() (Step, bool) {
	home := m.CodexHome
	if home == "" {
		home = filepath.Join(m.Home, ".codex")
	}
	entries, _ := os.ReadDir(home)
	if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() != agentsOfXP }) && !m.InPath("codex") {
		return Step{}, false
	}
	step := Step{What: "register " + m.Name + " in Codex", State: Missing, Command: "codex mcp add " + m.Name + " -- " + m.Command + " mcp"}
	file := filepath.Join(home, "config.toml")
	var config struct {
		Servers map[string]struct {
			Command string   `toml:"command"`
			Args    []string `toml:"args"`
		} `toml:"mcp_servers"`
	}
	if err := readFile(file, &config, toml.Unmarshal); err != nil {
		return step.unknownWhen(err), true
	}
	for _, server := range config.Servers {
		if m.runs(server.Command, server.Args) {
			return Step{}, false
		}
	}
	return step, true
}

// The tables that the README gives to install xp with mise.
const (
	release   = "br-arruda/xp-mcp-server"
	toolAlias = "[tool_alias]\nxp = \"github:" + release + "\""
	settings  = "[settings]\nminimum_release_age_excludes = [\"xp\"]"
	toolsXP   = "[tools.xp]\nversion = \"latest\"\nbin = \"xp\""
)

type miseFile struct {
	Tools    map[string]any    `toml:"tools"`
	Aliases  map[string]string `toml:"tool_alias"`
	Settings struct {
		Excludes []string `toml:"minimum_release_age_excludes"`
	} `toml:"settings"`
}

func (m Machine) mise() (Step, bool) {
	var files []string
	for _, name := range []string{"mise.toml", ".mise.toml"} {
		if file := filepath.Join(m.Repository, name); m.Repository != "" && exists(file) {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return Step{}, false
	}
	var failures []error
	var first miseFile
	for n, file := range files {
		var read miseFile
		failures = append(failures, readFile(file, &read, toml.Unmarshal))
		if read.declaresXP() {
			return Step{}, false
		}
		if n == 0 {
			first = read
		}
	}
	var lines []string
	if first.Aliases["xp"] != "github:"+release {
		lines = append(lines, toolAlias)
	}
	if !slices.Contains(first.Settings.Excludes, "xp") {
		lines = append(lines, settings)
	}
	step := Step{What: "declare xp in " + files[0] + ", joining the tables it already has", State: Missing,
		Command: strings.Join(append(lines, toolsXP), "\n\n")}
	return step.unknownWhen(failures...), true
}

func (f miseFile) declaresXP() bool {
	for tool := range f.Tools {
		_, backend, _ := strings.Cut(f.Aliases[tool], ":")
		_, named, _ := strings.Cut(tool, ":")
		if tool == "xp" || named == release || backend == release {
			return true
		}
	}
	return false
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

// anyRuns answers whether a server of the assistant is started with this program.
func (m Machine) anyRuns(servers map[string]json.RawMessage) bool {
	for _, raw := range servers {
		var server struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}
		if json.Unmarshal(raw, &server) == nil && m.runs(server.Command, server.Args) {
			return true
		}
	}
	return false
}

// runs answers whether the command starts the server of this program, by its name or by any path to it.
func (m Machine) runs(command string, args []string) bool {
	return filepath.Base(command) == m.Name && len(args) > 0 && args[0] == "mcp"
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
