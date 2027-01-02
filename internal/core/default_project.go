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

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

const projectVariable = "XP_PROJECT"

const (
	FromVariable    = "variable"
	FromFolder      = "folder"
	FromOnlyProject = "only_project"
	fromSession     = "session"
)

type UsedProject struct {
	Organization string `json:"organization,omitempty"`
	Project      string `json:"project,omitempty"`
	From         string `json:"from,omitempty"`
	Folder       string `json:"folder"`
	OverriddenBy string `json:"variable,omitempty"`
	// The variable of the organization gives another, so what names no organization here passes over the default.
	PassedOverBy string `json:"organization_variable,omitempty"`
}

// The person may correct the choice while a server runs, so a server that gets this refusal looks at the default again.
type NotChosen struct{ error }

func (n NotChosen) Unwrap() error { return n.error }

// What happens while a server runs, as another default or another project, must not take its next calls to another project,
// nor to another organization.
type Session struct {
	mutex               sync.Mutex
	organization, label string
}

func (s *Session) Organization() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.organization
}

func (s *Session) project(organization string) string {
	if s == nil {
		return ""
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.organization != organization {
		return ""
	}
	return s.label
}

func (s *Session) keep(organization, label string) (held string) {
	if s == nil {
		return label
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.label == "" {
		s.organization, s.label = organization, label
	}
	if s.organization != organization {
		return label
	}
	return s.label
}

func (w Workspace) InSession(session *Session) Workspace {
	w.session = session
	return w
}

type unknownProject struct{ error }

func (u unknownProject) Unwrap() error { return u.error }

// The error waits for who needs the default, because a command that names its project does not.
type folderDefault struct {
	folder              string
	mark                string
	organization, label string
	err                 error
}

type keptDefault struct {
	// The name of the file is a digest, which does not tell a person the folder.
	Folder       string `json:"folder"`
	Organization string `json:"organization"`
	Project      string `json:"project"`
	Mark         string `json:"mark"`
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

// The system is asked, because a folder of Windows may tell the case of the letters apart, and one of macOS may not.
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

// The file commondir has the time in which git made a linked worktree, for git writes it then and never again. In a clone no
// file does the same, so another clone of the same repository is taken for it.
func markOf(here checkout) string {
	if here.outside != nil {
		return "folder in no repository"
	}
	if info, err := os.Stat(filepath.Join(here.gitDir, "commondir")); err == nil {
		// A copy that was restored, and some file systems, keep only the second.
		return "worktree of " + info.ModTime().UTC().Format(time.RFC3339)
	}
	return "clone of " + here.repository.Organization + "/" + here.repository.Name
}

func readDefault(here checkout) folderDefault {
	folder := here.folder
	found := folderDefault{folder: folder, mark: markOf(here)}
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
	if err == nil && (kept.Organization == "" || kept.Project == "") {
		err = errors.New("it does not name both the organization and the project")
	}
	if err != nil {
		found.err = NotChosen{fmt.Errorf("the default project of %s cannot be read from %s: %w; run xp use <project> to set it again", folder, file, err)}
	}
	if err == nil && kept.Mark != found.mark {
		why := "was not set for the checkout that is there now, or its origin is another now; run xp use <project> to set the one of this checkout"
		if here.outside != nil {
			why = "was set for a checkout that is not there any more; run xp use <project> to set the one of this folder"
		}
		found.err = NotChosen{fmt.Errorf("the default project of %s, %q of the organization %q, %s, or xp use --clear to have none", folder, kept.Project, kept.Organization, why)}
	}
	found.organization, found.label = kept.Organization, kept.Project
	return found
}

func (d folderDefault) keep() (err error) {
	file, err := fileOfDefault(d.folder)
	if err != nil {
		return err
	}
	content, err := json.Marshal(keptDefault{Folder: d.folder, Organization: d.organization, Project: d.label, Mark: d.mark})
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

type naming struct{ label, from string }

func (w Workspace) nameProject(given string) (naming, error) {
	if given != "" {
		return naming{label: given}, nil
	}
	if label := os.Getenv(projectVariable); label != "" {
		return naming{label, FromVariable}, nil
	}
	if label := w.session.project(w.organization); label != "" {
		return naming{label, fromSession}, nil
	}
	// A default that cannot be read may not say its organization, and is then of the one of the checkout.
	if kept := cmp.Or(w.byDefault.organization, w.repository.Organization); w.isNamed && kept != "" && kept != w.organization {
		return naming{from: FromOnlyProject}, nil
	}
	if w.byDefault.err != nil {
		return naming{}, w.byDefault.err
	}
	if w.byDefault.label != "" {
		return naming{w.byDefault.label, FromFolder}, nil
	}
	return naming{from: FromOnlyProject}, nil
}

func (w Workspace) explain(named naming, err error) error {
	if _, unknown := errors.AsType[unknownProject](err); !unknown || named.from == "" {
		return err
	}
	who := map[string]string{
		FromVariable: "the variable " + projectVariable + " names", FromFolder: "the default of " + w.byDefault.folder + " names", fromSession: "until now this session was of",
	}[named.from]
	projects, failed := w.projects("")
	if failed != nil {
		return failed
	}
	labels := labelsOf(projects, w.belongs)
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

func (w Workspace) UseProject(label string) (UsedProject, error) {
	if w.organization == "" {
		return UsedProject{}, errNotOpened
	}
	if label == "" {
		return UsedProject{}, errors.New("the label of the project is empty")
	}
	chosen, err := w.chooseHere(label)
	if err != nil {
		return UsedProject{}, err
	}
	if err := w.keepDefault(chosen); err != nil {
		return UsedProject{}, err
	}
	used := UsedProject{Organization: w.organization, Project: chosen, From: FromFolder, Folder: w.byDefault.folder}
	if first := os.Getenv(projectVariable); first != chosen {
		used.OverriddenBy = first
	}
	if first := os.Getenv(organizationVariable); first != w.organization {
		used.PassedOverBy = first
	}
	return used, nil
}

func (d folderDefault) names(organization, label string) bool {
	return d.organization == organization && d.label == label
}

// isOfNoCheckout is of a project that this folder, which is no checkout, has as its default: nothing else ties the two.
func (w Workspace) isOfNoCheckout(project records.Project) bool {
	here := w.byDefault
	return w.outside != nil && here.err == nil && here.organization == w.organization && here.label == project.Label
}

func (w Workspace) keepDefault(label string) error {
	w.byDefault.organization, w.byDefault.label = w.organization, label
	return w.byDefault.keep()
}

// ClearDefault reads nothing of the default and asks for no organization, so that it works also for a default that is
// refused, and where nothing else says the organization.
func ClearDefault(workingDir string) (UsedProject, bool, error) {
	// The git that finds the repository is a program that the person confirmed.
	if _, err := readConfig(); err != nil {
		return UsedProject{}, false, err
	}
	here, err := findFolder(workingDir)
	if err != nil {
		return UsedProject{}, false, err
	}
	file, err := fileOfDefault(here.folder)
	if err == nil {
		err = inuse.Remove(file, nil)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return UsedProject{Folder: here.folder}, false, nil
	}
	return UsedProject{Folder: here.folder}, err == nil, err
}

// OrganizationToTell answers the organization where the machine has the records of others too.
func (w Workspace) OrganizationToTell() string {
	if here, err := w.config.Organizations(); err != nil || len(here) < 2 {
		return ""
	}
	return w.organization
}

// WroteIn answers the project of the write, unless it is the only one that it could be.
func (w Workspace) WroteIn() string {
	if w.exchanges == nil || w.exchanges.wroteIn == "" {
		return ""
	}
	if w.OrganizationToTell() != "" {
		return w.exchanges.wroteIn
	}
	isOther := func(project records.Project) bool {
		return project.Label != w.exchanges.wroteIn && w.belongs(project)
	}
	isOfAnother := func(project records.Project) bool {
		return project.Label == w.exchanges.wroteIn && !w.belongs(project)
	}
	if projects := w.projectsNow(); !slices.ContainsFunc(projects, isOther) && !slices.ContainsFunc(projects, isOfAnother) {
		return ""
	}
	return w.exchanges.wroteIn
}

func (w Workspace) ReadUsedProject() (UsedProject, error) {
	if w.organization == "" {
		return UsedProject{}, errNotOpened
	}
	named, err := w.nameProject("")
	if err != nil {
		return UsedProject{}, err
	}
	chosen, err := w.chooseRefreshed("")
	return UsedProject{Organization: w.organization, Project: chosen, From: named.from, Folder: w.byDefault.folder}, err
}

func (w Workspace) Labels() ([]string, error) {
	if w.organization == "" {
		return nil, errNotOpened
	}
	w.refresh()
	labels, err := w.labels()
	if err != nil || len(labels) > 0 {
		return labels, err
	}
	// Only the refusal of a choice says why there is no project, and it comes after another look at the remote.
	_, none := w.chooseLookingAgain("")
	if labels, err = w.labels(); err != nil || len(labels) > 0 {
		return labels, err
	}
	return nil, none
}

func (w Workspace) labels() ([]string, error) {
	projects, err := w.projects("")
	return labelsOf(projects, func(project records.Project) bool { return w.refuseHost(project) == nil }), err
}

// The network is slow, so it is waited for only when the project is not here, as in the first use.
func (w Workspace) chooseHere(given string) (string, error) {
	named, err := w.nameProject(given)
	if err != nil {
		return "", err
	}
	chosen, err := w.chooseProject(named.label)
	if _, isHeld := errors.AsType[gitstore.Held](err); err != nil && !isHeld {
		return w.chooseRefreshed(given)
	}
	if err == nil && given == "" && w.session.keep(w.organization, chosen) != chosen && named.from != FromVariable {
		return w.chooseHere(given)
	}
	return chosen, err
}

func (w Workspace) chooseRefreshed(given string) (string, error) {
	named, err := w.nameProject(given)
	if err != nil {
		return "", err
	}
	w.refresh()
	chosen, err := w.chooseLookingAgain(named.label)
	if err == nil && given == "" && w.session.keep(w.organization, chosen) != chosen && named.from != FromVariable {
		return w.chooseRefreshed(given)
	}
	return chosen, w.explain(named, err)
}

func (w Workspace) chooseLookingAgain(label string) (string, error) {
	chosen, err := w.chooseProject(label)
	_, none := errors.AsType[noProject](err)
	_, unknown := errors.AsType[unknownProject](err)
	if (none || unknown) && w.lookAgain() {
		return w.chooseProject(label)
	}
	return chosen, err
}
