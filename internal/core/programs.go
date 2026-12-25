package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/editor"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

// Program is one that xp calls, as it is now.
type Program struct {
	Name string `json:"name"`
	// The one in use, or the one that was confirmed and is gone, or that waits for a confirmation.
	Path      string `json:"path,omitempty"`
	Confirmed bool   `json:"confirmed"`
	Problem   string `json:"problem,omitempty"`
}

// HostEditor is the editor that xp would open on this host.
type HostEditor struct {
	// The program and the arguments that go before the file.
	Command []string `json:"command,omitempty"`
	// Where the person named it.
	From    string `json:"from,omitempty"`
	Problem string `json:"problem,omitempty"`
}

func readConfig() (config.Config, error) {
	home, err := userhome.Folder()
	if err != nil {
		return config.Config{}, err
	}
	read, err := config.Read(home)
	program.Use(read.Programs)
	return read, err
}

// Editor answers the editor that the person named on this host.
func Editor() (editor.Editor, error) {
	read, err := readConfig()
	if err != nil {
		return editor.Editor{}, err
	}
	return editorOf(read)
}

func editorOf(read config.Config) (editor.Editor, error) {
	home, err := userhome.Folder()
	if err != nil {
		return editor.Editor{}, err
	}
	return editor.Choose(read.Editor, config.File(home))
}

// editorNow answers the editor of this host, with the reason when it cannot be started. It takes the configuration
// that was read, because reading it again forgets what was already told about the programs.
func editorNow(read config.Config) HostEditor {
	chosen, err := editorOf(read)
	if err == nil {
		err = chosen.Startable()
	}
	now := HostEditor{From: chosen.From()}
	if chosen.Program != "" {
		now.Command = chosen.Words()
	}
	if err != nil {
		now.Problem = err.Error()
	}
	return now
}

// FindProgram answers what there is of a program with what is confirmed now.
func FindProgram(name string) (program.Finding, error) {
	_, err := readConfig()
	return program.Find(name), err
}

// ReadPrograms answers the programs that xp depends on. It needs no repository.
func ReadPrograms() ([]Program, error) {
	if _, err := readConfig(); err != nil {
		return nil, err
	}
	return programsNow(), nil
}

func programsNow() []Program {
	var all []Program
	for _, name := range program.Names() {
		found := program.Find(name)
		one := Program{Name: name, Path: found.Kept, Confirmed: found.Kept != ""}
		if !one.Confirmed {
			one.Path = found.Found
		}
		if err := found.Err(); err != nil {
			one.Problem = err.Error()
		}
		all = append(all, one)
	}
	return all
}

// UnconfirmedPrograms answers what was found of each program that any command may call, on a host where none of them
// was confirmed yet, and nothing on any other.
func UnconfirmedPrograms() ([]program.Finding, error) {
	read, err := readConfig()
	if err != nil {
		return nil, err
	}
	var all []program.Finding
	for _, name := range program.Names() {
		if name == program.PreCommit {
			continue
		}
		if read.Programs.Kept[name] != "" {
			return nil, nil
		}
		all = append(all, program.Find(name))
	}
	return all, nil
}

// SayFound is the sentence with what was found of each.
func SayFound(all []program.Finding) string {
	var found []string
	for _, one := range all {
		if one.Found == "" {
			found = append(found, one.Name+" nowhere")
			continue
		}
		found = append(found, one.Name+" at "+one.Where())
	}
	return "the programs that xp calls were not confirmed on this host yet, so nothing was created; the PATH finds " + strings.Join(found, ", ")
}

// ConfirmPrograms keeps the path that the person gave for each program. Whatever else the PATH finds now is what
// they did not want, so it is not asked about again.
func ConfirmPrograms(given map[string]string) error {
	if _, err := readConfig(); err != nil {
		return err
	}
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	chosen := map[string]string{}
	var declined []string
	for _, name := range slices.Sorted(maps.Keys(given)) {
		path, err := program.Full(name, given[name])
		if err != nil {
			return fmt.Errorf("%w; nothing was confirmed", err)
		}
		chosen[name] = path
		if found := program.Find(name).Found; found != "" && !program.Same(found, path) {
			declined = append(declined, found)
		}
	}
	if err := config.KeepPrograms(home, chosen, declined); err != nil {
		return err
	}
	_, err = readConfig()
	return err
}
