// Package config reads what the person says, for this host, about where the records are, which programs xp
// calls and which editor it opens, and keeps what they confirm about the programs and answer about the hooks.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/editor"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
	"github.com/pelletier/go-toml/v2"
)

// Place is a repository of records: its folder, and the address of its remote or nothing.
type Place struct{ Folder, Remote string }

type Config struct {
	folder              string
	remotes             map[string]string
	DefaultOrganization string
	// CreateWithoutRepository is the yes of the person, for this host, to projects created outside any git repository.
	CreateWithoutRepository bool
	Programs                program.Choice
	// Editor has no program when the person named none.
	Editor editor.Editor
	// Hooks has, by the folder of a repository of records, whether the person accepted its hooks on this host.
	Hooks map[string]bool
}

func (c Config) Of(organization string) Place {
	return Place{Folder: filepath.Join(c.folder, filepath.FromSlash(organization)), Remote: c.remotes[organization]}
}

// RefuseRecordsOfBefore is for before anything is read or created. Before each organization had a repository of its own, the
// folder of all of them was one, and a repository made inside it would take and send its files as if they were new.
func (c Config) RefuseRecordsOfBefore() error {
	for _, name := range []string{".git", records.ModelFile} {
		if _, err := os.Lstat(filepath.Join(c.folder, name)); err == nil {
			return fmt.Errorf("the records in %s are of before the model by organization, because that folder itself has %s, so xp reads and changes nothing; "+
				"move that folder away first, and %s", c.folder, name, howToPass)
		}
	}
	return nil
}

const howToPass = "pass its records to the new model by " + records.WhatPasses

func (c Config) Organizations() ([]string, error) {
	entries, err := os.ReadDir(c.folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var names []string
	for _, entry := range entries {
		if _, notThere := os.Stat(filepath.Join(c.folder, entry.Name(), ".git", "HEAD")); notThere == nil && RefuseOrganization(entry.Name()) == nil {
			names = append(names, entry.Name())
		}
	}
	return names, err
}

// With a name such as ../acme, the records would be looked for out of the folder of all of them.
func RefuseOrganization(name string) error {
	impossible := func(part string) bool {
		return part == "" || strings.HasPrefix(part, ".") || strings.TrimSpace(part) != part
	}
	if strings.ContainsAny(name, `\:`) || slices.ContainsFunc(strings.Split(name, "/"), impossible) {
		return fmt.Errorf("%q is not the name of an organization; write it as the origin of a repository has it, such as acme in git@example.com:acme/shop.git", name)
	}
	return nil
}

// wholePath says how a whole path starts on the system of this host, and aGit is a whole path of git there, in TOML.
var wholePath, aGit = func() (string, string) {
	if runtime.GOOS == "windows" {
		return `from its drive, as C:\, or from ~\`, `'C:\Program Files\Git\cmd\git.exe'`
	}
	return "from / or from ~/", `"/usr/bin/git"`
}()

var example = `write it as in:
folder = "~/records"
default-organization = "acme"
create-without-repository = true

[organizations.acme]
remote = "git@example.com:acme/records.git"

[programs]
git = ` + aGit + `

[editor]
command = "code"
args = ["--wait"]

[hooks]
"~/records/acme" = true`

type document[Folder, Remote, Program, Command any] struct {
	Folder              Folder                          `toml:"folder"`
	DefaultOrganization string                          `toml:"default-organization"`
	WithoutRepository   bool                            `toml:"create-without-repository"`
	Organizations       map[string]organization[Remote] `toml:"organizations"`
	Programs            programs[Program]               `toml:"programs"`
	Editor              *editorTable[Command]           `toml:"editor"`
	Hooks               map[string]bool                 `toml:"hooks"`
}

type editorTable[Command any] struct {
	Command *Command `toml:"command"`
	Args    []string `toml:"args"`
}

type programs[Program any] struct {
	Git Program `toml:"git"`
	Ps  Program `toml:"ps"`
	// An older xp opened the editor through sh, and confirmed it; whatever it is, nothing reads it.
	Sh        any       `toml:"sh"`
	PreCommit Program   `toml:"pre-commit"`
	Declined  []Program `toml:"declined"`
}

type organization[Remote any] struct {
	Remote Remote `toml:"remote"`
}

// What these types refuse is refused while the file is decoded, when its line is still known. They are
// structures because the decoder puts a text in a string without asking.
type (
	givenFolder  struct{ text string }
	givenRemote  struct{ text string }
	givenProgram struct{ givenFolder }
	givenCommand struct{ givenFolder }
)

func (c *givenCommand) UnmarshalText(text []byte) error {
	switch c.text = string(text); {
	case c.text == "":
		return errors.New("the command of [editor] is empty; write the program of the editor, or take the table out")
	case c.isName(), c.isWhole():
		return nil
	}
	return fmt.Errorf("the command %q is relative; write a name that the PATH finds, or its whole path, %s", c.text, wholePath)
}

func (f *givenFolder) UnmarshalText(text []byte) error { return f.take("folder", text) }

func (p *givenProgram) UnmarshalText(text []byte) error { return p.take("program", text) }

func (f *givenFolder) take(what string, text []byte) error {
	if f.text = string(text); !f.isWhole() {
		return fmt.Errorf("the %s %q is relative; write its whole path, %s", what, f.text, wholePath)
	}
	return nil
}

// isName is of a command that the PATH finds.
func (c givenCommand) isName() bool {
	return !strings.ContainsFunc(c.text, func(char rune) bool { return char < 0x80 && os.IsPathSeparator(uint8(char)) })
}

func (f givenFolder) isWhole() bool {
	_, fromHome := userhome.Within("", f.text)
	return fromHome || filepath.IsAbs(f.text)
}

func (r *givenRemote) UnmarshalText(text []byte) error {
	if r.text = string(text); r.text == "" {
		return errors.New("the remote is empty; write its address, or take the key out")
	}
	return nil
}

func (f givenFolder) in(home string) string {
	if path, fromHome := userhome.Within(home, f.text); fromHome {
		return path
	}
	return filepath.Clean(f.text)
}

// File is where the configuration of the host is.
func File(home string) string { return fileIn(home) }

func Read(home string) (Config, error) {
	content, err := contentOf(fileIn(home))
	if err != nil {
		return Config{}, err
	}
	return parse(fileIn(home), content, home)
}

func fileIn(home string) string {
	folder := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(home, ".config")
	}
	return filepath.Join(folder, "xp", "config.toml")
}

func contentOf(file string) ([]byte, error) {
	content, err := os.ReadFile(file)
	if leadsTo, notALink := os.Readlink(file); errors.Is(err, fs.ErrNotExist) && notALink == nil {
		return nil, fmt.Errorf("%s is a link to %s, which does not exist, so where the records are is not known; correct the link, or remove it", file, leadsTo)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return content, nil
}

func parse(file string, content []byte, home string) (Config, error) {
	// The decoder gives the types below also a number, as a text, and without its line.
	if err := decode(content, &document[string, string, string, string]{}); err != nil {
		return Config{}, withPlace(file, err, "; "+example)
	}
	var written document[givenFolder, givenRemote, givenProgram, givenCommand]
	if err := decode(content, &written); err != nil {
		return Config{}, withPlace(file, err, "")
	}
	found, err := placesIn(written, home)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	found.Programs = choiceIn(written.Programs, home)
	if found.Editor, err = editorIn(written.Editor, home); err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	if found.Hooks, err = hooksIn(written.Hooks, home); err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	return found, nil
}

func choiceIn(written programs[givenProgram], home string) program.Choice {
	choice := program.Choice{Kept: map[string]string{}}
	for name, given := range map[string]givenProgram{"git": written.Git, "ps": written.Ps, program.PreCommit: written.PreCommit} {
		if given.text != "" {
			choice.Kept[name] = given.in(home)
		}
	}
	for _, given := range written.Declined {
		choice.Declined = append(choice.Declined, given.in(home))
	}
	return choice
}

func editorIn(written *editorTable[givenCommand], home string) (editor.Editor, error) {
	switch {
	case written == nil:
		return editor.Editor{}, nil
	case written.Command == nil:
		return editor.Editor{}, errors.New("the table [editor] has args and no command; write the program of the editor in command")
	case written.Command.isName():
		return editor.Editor{Program: written.Command.text, Args: written.Args}, nil
	}
	return editor.Editor{Program: written.Command.in(home), Args: written.Args}, nil
}

func hooksIn(written map[string]bool, home string) (map[string]bool, error) {
	found := map[string]bool{}
	for name, accepted := range written {
		var given givenFolder
		if err := given.UnmarshalText([]byte(name)); err != nil {
			return nil, err
		}
		folder := given.in(home)
		if _, twice := (Config{Hooks: found}).AnswerAbout(folder); twice {
			return nil, fmt.Errorf("the folder %s has two answers in the table [hooks]; keep one", folder)
		}
		found[folder] = accepted
	}
	return found, nil
}

func decode(content []byte, into any) error {
	return toml.NewDecoder(bytes.NewReader(content)).DisallowUnknownFields().Decode(into)
}

func withPlace(file string, err error, whatToWrite string) error {
	text := strings.TrimPrefix(err.Error(), "toml: ")
	if unknown, isUnknown := errors.AsType[*toml.StrictMissingError](err); isUnknown {
		err = &unknown.Errors[0]
		key := unknown.Errors[0].Key()
		text = fmt.Sprintf("the key %q is unknown", strings.Join(key, "."))
		if key[0] == "remote" || key[0] == "projects" {
			text += ", because it is of before the model by organization; if this machine has records of then, " + howToPass
		}
	}
	if placed, hasPlace := errors.AsType[*toml.DecodeError](err); hasPlace {
		// What the decoder says of it names the types of this program.
		if strings.Contains(text, "cannot decode") || strings.Contains(text, "cannot store") {
			text = fmt.Sprintf("the value of %q is not of the kind it takes", strings.Join(placed.Key(), "."))
		}
		line, _ := placed.Position()
		file = fmt.Sprintf("%s:%d", file, line)
	}
	return fmt.Errorf("%s: %s%s", file, text, whatToWrite)
}

func placesIn(written document[givenFolder, givenRemote, givenProgram, givenCommand], home string) (Config, error) {
	if written.Folder.text == "" {
		written.Folder.text = "~/.local/share/xp"
	}
	found := Config{folder: written.Folder.in(home), remotes: map[string]string{}, DefaultOrganization: written.DefaultOrganization,
		CreateWithoutRepository: written.WithoutRepository}
	if found.DefaultOrganization != "" {
		if err := RefuseOrganization(found.DefaultOrganization); err != nil {
			return Config{}, fmt.Errorf("default-organization: %w", err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(written.Organizations)) {
		if err := RefuseOrganization(name); err != nil {
			return Config{}, fmt.Errorf("the table [organizations]: %w", err)
		}
		found.remotes[name] = written.Organizations[name].Remote.text
	}
	return found, nil
}
