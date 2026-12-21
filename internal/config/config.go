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
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
	"github.com/pelletier/go-toml/v2"
)

// Place is a repository of records: its folder, and the address of its remote or nothing.
type Place struct{ Folder, Remote string }

type Config struct {
	general  Place
	projects map[string]Place
	Programs program.Choice
	// Editor has no program when the person named none.
	Editor editor.Editor
	// Hooks has, by the folder of a repository of records, whether the person accepted its hooks on this host.
	Hooks map[string]bool
}

func (c Config) Of(repository, project string) Place {
	if place, hasItsOwn := c.projects[repository+"/"+project]; hasItsOwn {
		return place
	}
	return c.general
}

// AllOf answers, each once, the places where a project of the repository may be.
func (c Config) AllOf(repository string) []Place {
	places := []Place{c.general}
	for _, name := range slices.Sorted(maps.Keys(c.projects)) {
		place := c.projects[name]
		if inRepository, _ := splitName(name); inRepository == repository && !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return places
}

func splitName(name string) (repository, project string) {
	last := max(strings.LastIndex(name, "/"), 0)
	return name[:last], strings.TrimPrefix(name[last:], "/")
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
remote = "git@example.com:acme/records.git"

[projects."acme/repo/sample"]
folder = "~/other-records"
remote = "git@example.com:acme/other-records.git"

[programs]
git = ` + aGit + `

[editor]
command = "code"
args = ["--wait"]

[hooks]
"~/records" = true`

type document[Folder, Remote, Program, Command any] struct {
	Folder   Folder                           `toml:"folder"`
	Remote   Remote                           `toml:"remote"`
	Projects map[string]entry[Folder, Remote] `toml:"projects"`
	Programs programs[Program]                `toml:"programs"`
	Editor   *editorTable[Command]            `toml:"editor"`
	Hooks    map[string]bool                  `toml:"hooks"`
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

type entry[Folder, Remote any] struct {
	Folder Folder `toml:"folder"`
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
		text = fmt.Sprintf("the key %q is unknown", strings.Join(unknown.Errors[0].Key(), "."))
	}
	if placed, hasPlace := errors.AsType[*toml.DecodeError](err); hasPlace {
		line, _ := placed.Position()
		file = fmt.Sprintf("%s:%d", file, line)
	}
	return fmt.Errorf("%s: %s%s", file, text, whatToWrite)
}

func placesIn(written document[givenFolder, givenRemote, givenProgram, givenCommand], home string) (Config, error) {
	if written.Folder.text == "" {
		written.Folder.text = "~/.local/share/xp"
	}
	found := Config{general: Place{Folder: written.Folder.in(home), Remote: written.Remote.text}, projects: map[string]Place{}}
	// A repository has one origin, whoever of its projects says it.
	remotes := map[string]string{found.general.Folder: found.general.Remote}
	for _, name := range slices.Sorted(maps.Keys(written.Projects)) {
		given := written.Projects[name]
		if err := refuseName(name); err != nil {
			return Config{}, err
		}
		if given.Folder.text == "" {
			if given.Remote.text != "" {
				return Config{}, fmt.Errorf("the project %q has a remote and no folder; write the folder of the repository that has this remote", name)
			}
			continue
		}
		folder := given.Folder.in(home)
		if known := remotes[folder]; known != "" && given.Remote.text != "" && known != given.Remote.text {
			return Config{}, fmt.Errorf("the folder %s has two remotes, one of them in the project %q; write the same remote, or another folder", folder, name)
		}
		if given.Remote.text != "" {
			remotes[folder] = given.Remote.text
		}
		found.projects[name] = Place{Folder: folder}
	}
	found.general.Remote = remotes[found.general.Folder]
	for name, place := range found.projects {
		found.projects[name] = Place{Folder: place.Folder, Remote: remotes[place.Folder]}
	}
	return found, nil
}

// A name that no repository can have would be as none, and the project would go to the general place.
func refuseName(name string) error {
	repository, _ := splitName(name)
	impossible := func(part string) bool {
		return part == "" || strings.HasPrefix(part, ".") || strings.Contains(part, `\`) || strings.TrimSpace(part) != part
	}
	if !strings.Contains(repository, "/") || slices.ContainsFunc(strings.Split(name, "/"), impossible) ||
		strings.Contains(repository, ":") || strings.HasSuffix(repository, ".git") {
		return fmt.Errorf(`the project %q is not named by its whole name; write [projects."<organization>/<repository>/<project>"]`, name)
	}
	return nil
}
