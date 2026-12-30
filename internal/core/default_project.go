package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

const projectVariable = "XP_PROJECT"

// Where the project of a command comes from, when the command names none.
const (
	FromVariable    = "variable"
	FromFolder      = "folder"
	FromOnlyProject = "only_project"
)

// UsedProject is the project of a command that names none.
type UsedProject struct {
	Project string `json:"project"`
	From    string `json:"from"`
	// The top of the checkout, which has the default.
	Folder string `json:"folder"`
	// What the variable names, when it comes before the default that was just set.
	Variable string `json:"variable,omitempty"`
}

// NotChosen refuses by what the person may change while a server runs, which then has to look at the default again.
type NotChosen struct{ error }

func (n NotChosen) Unwrap() error { return n.error }

type unknownProject struct{ error }

func (u unknownProject) Unwrap() error { return u.error }

// folderDefault is the default as it was when the workspace was opened. What is wrong with its file is said only to who
// needs it.
type folderDefault struct {
	folder string
	label  string
	err    error
}

type keptDefault struct {
	// For the person who opens the file, whose name does not say it.
	Folder  string `json:"folder"`
	Project string `json:"project"`
}

// fileOfDefault does not follow XDG_STATE_HOME, because Codex does not hand it to the server, which would then use
// another project than the command line.
func fileOfDefault(folder string) (string, error) {
	home, err := userhome.Folder()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(folder))
	return filepath.Join(home, ".local", "state", "xp", "defaults", hex.EncodeToString(sum[:16])+".json"), nil
}

func readDefault(folder string) folderDefault {
	found := folderDefault{folder: folder}
	file, err := fileOfDefault(folder)
	if err != nil {
		found.err = err
		return found
	}
	content, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return found
	}
	var kept keptDefault
	if err == nil {
		err = json.Unmarshal(content, &kept)
	}
	if err == nil && kept.Project == "" {
		err = errors.New("it names no project")
	}
	if err != nil {
		found.err = NotChosen{fmt.Errorf("the default project of %s cannot be read from %s: %w; run xp use <project> to set it again", folder, file, err)}
	}
	found.label = kept.Project
	return found
}

func (d folderDefault) keep() (err error) {
	file, err := fileOfDefault(d.folder)
	if err != nil {
		return err
	}
	content, err := json.Marshal(keptDefault{Folder: d.folder, Project: d.label})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	// Another command may read it meanwhile, and half of it would be refused.
	beside, err := os.CreateTemp(filepath.Dir(file), ".default-*")
	if err != nil {
		return err
	}
	_, err = beside.Write(append(content, '\n'))
	if err = errors.Join(err, beside.Close()); err == nil {
		err = inuse.Replace(beside.Name(), file, nil)
	}
	if err != nil {
		return errors.Join(err, os.Remove(beside.Name()))
	}
	return nil
}

// naming is the label that a command goes by, and where it comes from: nothing when the command gave it.
type naming struct{ label, from string }

func (w Workspace) nameProject(given string) (naming, error) {
	if given != "" {
		return naming{label: given}, nil
	}
	if label := os.Getenv(projectVariable); label != "" {
		return naming{label, FromVariable}, nil
	}
	if w.byDefault.err != nil {
		return naming{}, w.byDefault.err
	}
	if w.byDefault.label != "" {
		return naming{w.byDefault.label, FromFolder}, nil
	}
	return naming{from: FromOnlyProject}, nil
}

// explain says, of a label that the command did not give, who named it and what to run.
func (w Workspace) explain(named naming, err error) error {
	if _, unknown := errors.AsType[unknownProject](err); !unknown || named.from == "" {
		return err
	}
	who, next := "the variable "+projectVariable+" names", "give the variable, or --project, one of %s"
	if named.from == FromFolder {
		who, next = "the default of "+w.byDefault.folder+" names", "run xp use <project> with one of %s"
	}
	labels, failed := w.labels()
	if failed != nil {
		return failed
	}
	if len(labels) == 0 {
		_, none := w.chooseProject("")
		return NotChosen{fmt.Errorf("%s project %q, and %w", who, named.label, none)}
	}
	return NotChosen{fmt.Errorf("%s a project that is not here: %w; "+next, who, err, quoted(labels))}
}

// UseProject makes the project the default of the folder.
func (w Workspace) UseProject(label string) (UsedProject, error) {
	if w.repository == (Repository{}) {
		return UsedProject{}, errNotOpened
	}
	chosen, err := w.chooseHere(label)
	if err != nil {
		return UsedProject{}, err
	}
	w.byDefault.label = chosen
	if err := w.byDefault.keep(); err != nil {
		return UsedProject{}, err
	}
	used := UsedProject{Project: chosen, From: FromFolder, Folder: w.byDefault.folder}
	if first := os.Getenv(projectVariable); first != chosen {
		used.Variable = first
	}
	return used, nil
}

// ReadUsedProject answers the project of a command that names none, and why it is that one.
func (w Workspace) ReadUsedProject() (UsedProject, error) {
	if w.repository == (Repository{}) {
		return UsedProject{}, errNotOpened
	}
	named, err := w.nameProject("")
	if err != nil {
		return UsedProject{}, err
	}
	chosen, err := w.chooseRefreshed("")
	return UsedProject{Project: chosen, From: named.from, Folder: w.byDefault.folder}, err
}

// Labels answers those of every project of the repository.
func (w Workspace) Labels() ([]string, error) {
	if w.repository == (Repository{}) {
		return nil, errNotOpened
	}
	places := w.placesOf("")
	w.refresh(places)
	labels, err := w.labels()
	if err != nil || len(labels) > 0 {
		return labels, err
	}
	// It looks at the remote again, and says why there is none, and what to do.
	_, none := w.chooseAmong(places, "")
	if labels, err = w.labels(); err != nil || len(labels) > 0 {
		return labels, err
	}
	return nil, none
}

// labels leaves out a project that is of another repository.
func (w Workspace) labels() ([]string, error) {
	projects, err := w.projectsIn(w.placesOf(""))
	if err != nil {
		return nil, err
	}
	var labels []string
	for _, project := range projects {
		if w.checkBelongs(project) == nil {
			labels = append(labels, project.Label)
		}
	}
	return labels, nil
}

// chooseHere does not wait for the network, except when the project is not here, as in the first use.
func (w Workspace) chooseHere(given string) (string, error) {
	named, err := w.nameProject(given)
	if err != nil {
		return "", err
	}
	chosen, err := w.chooseProject(named.label)
	if _, isHeld := errors.AsType[gitstore.Held](err); err != nil && !isHeld {
		return w.chooseRefreshed(given)
	}
	return chosen, err
}

func (w Workspace) chooseRefreshed(given string) (string, error) {
	named, err := w.nameProject(given)
	if err != nil {
		return "", err
	}
	places := w.placesOf(named.label)
	w.refresh(places)
	chosen, err := w.chooseAmong(places, named.label)
	return chosen, w.explain(named, err)
}

func (w Workspace) chooseAmong(places []config.Place, label string) (string, error) {
	chosen, err := w.chooseProject(label)
	if _, none := errors.AsType[noProject](err); none && w.lookAgain(places) {
		return w.chooseProject(label)
	}
	return chosen, err
}
