package core

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

const projectVariable = "XP_PROJECT"

// Where the project of a command comes from, when the command names none.
const (
	FromVariable    = "variable"
	FromFolder      = "folder"
	FromOnlyProject = "only_project"
	fromSession     = "session"
)

// UsedProject is the project of a command that names none.
type UsedProject struct {
	Project string `json:"project,omitempty"`
	From    string `json:"from,omitempty"`
	// The top of the checkout, which has the default.
	Folder string `json:"folder"`
	// What the variable names, when it comes before the default that was just set.
	Variable string `json:"variable,omitempty"`
}

// NotChosen refuses by what the person may change while a server runs, which then has to look at the default again.
type NotChosen struct{ error }

func (n NotChosen) Unwrap() error { return n.error }

// Session keeps the project that the calls of a server were of when they named none, so that nothing that happens
// meanwhile takes the next ones to another.
type Session struct {
	mutex sync.Mutex
	label string
}

func (s *Session) project() string {
	if s == nil {
		return ""
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.label
}

func (s *Session) keep(label string) {
	if s == nil {
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.label = cmp.Or(s.label, label)
}

// InSession answers the workspace for a call of a server.
func (w Workspace) InSession(session *Session) Workspace {
	w.session = session
	return w
}

type unknownProject struct{ error }

func (u unknownProject) Unwrap() error { return u.error }

// folderDefault is the default as it was when the workspace was opened. What is wrong with its file is said only to who
// needs it.
type folderDefault struct {
	folder string
	// It tells this folder from another that is later in its place. Nothing when git left nothing that says it.
	made  string
	label string
	err   error
}

type keptDefault struct {
	// For the person who opens the file, whose name does not say it.
	Folder  string `json:"folder"`
	Project string `json:"project"`
	Made    string `json:"made,omitempty"`
}

// fileOfDefault does not follow XDG_STATE_HOME, because Codex does not hand it to the server, which would then use
// another project than the command line.
func fileOfDefault(folder string) (string, error) {
	home, err := userhome.Folder()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(keyOf(folder)))
	return filepath.Join(home, ".local", "state", "xp", "defaults", hex.EncodeToString(sum[:16])+".json"), nil
}

// keyOf answers the same for one folder written in two cases of its letters, where the system takes both for it. It asks
// the system, because a folder of Windows may tell them apart, and one of macOS may not.
func keyOf(folder string) string {
	drive := filepath.VolumeName(folder)
	folder = strings.ToUpper(drive) + folder[len(drive):]
	lower := strings.ToLower(folder)
	given, err := os.Stat(folder)
	inLower, errOfLower := os.Stat(lower)
	if err == nil && errOfLower == nil && os.SameFile(given, inLower) {
		return lower
	}
	return folder
}

// madeAt answers when git made the checkout, by a file that it writes then and never again: the first is of a linked
// worktree, and the other of a clone. The number of the folder in the disk would not do, because it is given again, and
// not every system tells when a folder was created.
func madeAt(gitDir string) string {
	for _, once := range []string{"commondir", "description"} {
		if info, err := os.Stat(filepath.Join(gitDir, once)); err == nil {
			return info.ModTime().UTC().Format(time.RFC3339Nano)
		}
	}
	return ""
}

func readDefault(here checkout) folderDefault {
	folder := here.folder
	found := folderDefault{folder: folder, made: madeAt(here.gitDir)}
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
	if err == nil && kept.Made != "" && found.made != "" && kept.Made != found.made {
		found.err = NotChosen{fmt.Errorf("the default project of %s, %q, was set for another checkout, that was in the same place before; run xp use <project> to set the one of this checkout, or xp use --clear to have none", folder, kept.Project)}
	}
	found.label = kept.Project
	return found
}

func (d folderDefault) keep() (err error) {
	file, err := fileOfDefault(d.folder)
	if err != nil {
		return err
	}
	content, err := json.Marshal(keptDefault{Folder: d.folder, Project: d.label, Made: d.made})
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
	if label := w.session.project(); label != "" {
		return naming{label, fromSession}, nil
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
	who := map[string]string{
		FromVariable: "the variable " + projectVariable + " names", FromFolder: "the default of " + w.byDefault.folder + " names", fromSession: "until now this session was of",
	}[named.from]
	labels, failed := w.labels()
	if failed != nil {
		return failed
	}
	if len(labels) == 0 {
		_, none := w.chooseProject("")
		return NotChosen{fmt.Errorf("%s project %q, and %w", who, named.label, none)}
	}
	says := fmt.Sprintf("%s a project that is not here: %v; ", who, err)
	if named.from == FromFolder {
		return NotChosen{fmt.Errorf("%srun xp use <project> with one of %s", says, quoted(labels))}
	}
	return NotChosen{ArgumentError{Before: says + "give ", Argument: "project", After: ", with one of " + quoted(labels)}}
}

// UseProject makes the project the default of the folder.
func (w Workspace) UseProject(label string) (UsedProject, error) {
	if w.repository == (Repository{}) {
		return UsedProject{}, errNotOpened
	}
	if label == "" {
		return UsedProject{}, errors.New("the label of the project is empty")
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

// ClearDefault takes the default of the folder away, and answers whether there was one. It reads nothing of it, so that
// it works also for one that is refused.
func (w Workspace) ClearDefault() (UsedProject, bool, error) {
	file, err := fileOfDefault(w.byDefault.folder)
	if err == nil {
		err = inuse.Remove(file, nil)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return UsedProject{Folder: w.byDefault.folder}, false, nil
	}
	return UsedProject{Folder: w.byDefault.folder}, err == nil, err
}

// WroteIn answers the project of the last write, or nothing where the repository has only one.
func (w Workspace) WroteIn() string {
	if w.exchanges == nil || w.exchanges.wroteIn == "" {
		return ""
	}
	isOther := func(project records.Project) bool {
		return project.Label != w.exchanges.wroteIn && w.checkBelongs(project) == nil
	}
	if !slices.ContainsFunc(w.projectsNow(), isOther) {
		return ""
	}
	return w.exchanges.wroteIn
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
	if err == nil && given == "" {
		w.session.keep(chosen)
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
	if err == nil && given == "" {
		w.session.keep(chosen)
	}
	return chosen, w.explain(named, err)
}

func (w Workspace) chooseAmong(places []config.Place, label string) (string, error) {
	chosen, err := w.chooseProject(label)
	if _, none := errors.AsType[noProject](err); none && w.lookAgain(places) {
		return w.chooseProject(label)
	}
	return chosen, err
}
