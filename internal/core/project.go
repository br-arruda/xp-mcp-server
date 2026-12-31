package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

type Project struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func refuseLabel(label string) error {
	if err := ValidateProjectLabel(label); err != nil {
		return err
	}
	if slices.Contains(reservedLabels, label) {
		return fmt.Errorf("the project label %q is a word of the command line; a label cannot be any of: %s",
			label, strings.Join(reservedLabels, ", "))
	}
	return nil
}

// RefuseNewProject is for before the programs are confirmed, so that nothing is kept for a project that would be
// refused. Without a git that can be used yet, the repository is left for later.
func RefuseNewProject(workingDir, label string) error {
	if err := refuseLabel(label); err != nil {
		return err
	}
	git, err := FindProgram("git")
	if err != nil || git.Err() != nil {
		return err
	}
	_, err = FindRepository(workingDir)
	return err
}

type NewProject struct {
	Label string
	// The repository is not the one of the same name whose records are here under another host.
	Separate bool
}

func (w Workspace) CreateProject(request NewProject) (Project, error) {
	label := request.Label
	if err := refuseLabel(label); err != nil {
		return Project{}, err
	}
	if w.organization == "" {
		return Project{}, errNotOpened
	}
	if w.outside != nil {
		return Project{}, w.outside
	}
	// Another host may have created it, with settings that a new one would not have, or another project of this organization,
	// also since the last look at the remote; and so may the write in course, and the command that is at the remote, which
	// are waited for.
	w = w.AsItIsHere()
	out := w.store().ExchangeNow()
	if out.Held != nil {
		return Project{}, out.Held
	}
	w.keep(out)
	var isKept bool
	var err error
	if request.Separate {
		err = w.forgetSecondBacklogs()
	} else {
		isKept, err = w.refuseSecondBacklog(label)
	}
	if err != nil {
		return Project{}, err
	}
	err = w.store().Create(label, func(tree fs.FS) (gitstore.Change, error) {
		if isProject(tree, label) {
			return gitstore.Change{}, w.refuseLabelTaken(records.ReadProject(tree, label))
		}
		file, err := records.NewProject(label, w.identity())
		return gitstore.Change{Message: label + ": created", Files: []records.File{file}}, err
	}, func(fs.FS) error { return nil })
	if err != nil && isKept {
		err = errors.Join(err, w.store().Told(gitstore.Notices{MayBeSecond: []string{w.name() + "/" + label}}))
	}
	if err != nil {
		return Project{}, err
	}
	w.exchange()
	return Project{Label: label, Path: w.pathOf(label)}, nil
}

type Projects struct {
	Projects []ListedProject `json:"projects"`
}

type ListedProject struct {
	Label    string   `json:"label"`
	Problems []string `json:"problems,omitempty"`
}

// A project whose file is broken, or that is under another host, is listed with its problem rather than
// refusing the whole list, because the person needs the labels most when one of them is wrong.
func (w Workspace) ReadProjects() (Projects, error) {
	projects := Projects{Projects: []ListedProject{}}
	if w.organization == "" {
		return Projects{}, errNotOpened
	}
	w.refresh()
	found, err := w.projects()
	for _, project := range found {
		listed := ListedProject{Label: project.Label, Problems: w.problems(project.Problems)}
		if err := w.refuseHost(project); err != nil {
			listed.Problems = append(listed.Problems, err.Error())
		}
		projects.Projects = append(projects.Projects, listed)
	}
	return projects, err
}

// projects answers all the ones of the organization, by label.
func (w Workspace) projects() (projects []records.Project, err error) {
	err = w.toRead().Read(func(tree fs.FS) error {
		projects, err = listProjects(tree)
		return err
	})
	return projects, err
}

// projectsNow takes no lock, so that a notice makes no command wait for a write in course, nor say that there is one. What
// it does not see now is seen by the next command.
func (w Workspace) projectsNow() []records.Project {
	projects, _ := listProjects(os.DirFS(w.pathOf("")))
	return projects
}

// The folder may hold what earlier versions left, so a folder is a project only with its file.
func listProjects(tree fs.FS) ([]records.Project, error) {
	entries, err := fs.ReadDir(tree, ".")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var projects []records.Project
	for _, entry := range entries {
		if entry.IsDir() && isProject(tree, entry.Name()) {
			projects = append(projects, records.ReadProject(tree, entry.Name()))
		}
	}
	return projects, nil
}

// A file that cannot be opened is the problem of its own project.
func isProject(tree fs.FS, label string) bool {
	_, err := fs.Stat(tree, records.ProjectPath(label))
	return !errors.Is(err, fs.ErrNotExist)
}

// OfAnotherRepository refuses by the origin, which who keeps the workspace has to ask for again: the way on may be to change it.
type OfAnotherRepository struct{ error }

func (o OfAnotherRepository) Unwrap() error { return o.error }

func (w Workspace) refuseLabelTaken(project records.Project) error {
	if err := w.refuseRepository(project); err != nil {
		return fmt.Errorf("%w; a label is of one project in its organization, so give another", err)
	}
	return nil
}

func (w Workspace) refuseRepository(project records.Project) error {
	if recorded := project.Settings.Repository; recorded != "" && recorded != w.identity() {
		return OfAnotherRepository{fmt.Errorf("project %q belongs to the repository %s, not to %s", project.Label, recorded, w.identity())}
	}
	return nil
}

// refuseHost is for who names a project: it may be of any repository, but for one that may be this one under another host.
func (w Workspace) refuseHost(project records.Project) error {
	if !w.isUnderAnotherHost(project) {
		return nil
	}
	return w.refuseRepository(project)
}

// belongs is of the projects that the checkout tells. One whose file does not say its repository, as when it was written
// by hand, is of any.
func (w Workspace) belongs(project records.Project) bool {
	return w.isInRepository() && w.refuseRepository(project) == nil
}

func labelsOf(projects []records.Project, are func(records.Project) bool) (labels []string) {
	for _, project := range projects {
		if are(project) {
			labels = append(labels, project.Label)
		}
	}
	return labels
}

func (w Workspace) chooseProject(label string) (string, error) {
	projects, err := w.projects()
	if err != nil {
		return "", err
	}
	if label != "" {
		n := slices.IndexFunc(projects, func(project records.Project) bool { return project.Label == label })
		if n < 0 {
			return "", unknownProject{fmt.Errorf("project %q does not exist in the organization %q; its records would be in %s", label, w.organization, w.pathOf(label))}
		}
		return label, w.refuseHost(projects[n])
	}
	switch labels := labelsOf(projects, w.belongs); len(labels) {
	case 0:
		return "", w.refuseWithoutProject(projects)
	case 1:
		return labels[0], nil
	default:
		return "", NotChosen{fmt.Errorf("there is more than one project in this repository; give the label of one of %s", quoted(labels))}
	}
}

type noProject struct{ error }

func (w Workspace) refuseWithoutProject(others []records.Project) error {
	none, create := "there is no project of this repository", "create one"
	if w.outside != nil {
		create += " in the checkout of its repository"
		none = w.outside.Error() + ", so it tells no project"
	}
	none += fmt.Sprintf(" in the records of the organization %q, which are in %s; ", w.organization, w.pathOf(""))
	named := labelsOf(others, func(project records.Project) bool { return !w.isUnderAnotherHost(project) })
	switch {
	case w.mayLackWhatIsRemote():
		return NotChosen{noProject{errors.New(none + "create one only after what is on the remote is here")}}
	case slices.ContainsFunc(others, w.isUnderAnotherHost):
		return w.refuseUnderAnotherHost(others)
	case len(named) > 0:
		return NotChosen{noProject{ArgumentError{Before: none + "give ", Argument: "project", After: ", with one of " + quoted(named) + ", or " + create}}}
	case w.place().Remote == "":
		home, err := userhome.Folder()
		if err != nil {
			return err
		}
		none += "if another machine has the records, bring them by naming their remote in " + config.File(home) +
			", as https://github.com/br-arruda/xp-mcp-server#two-machines explains; otherwise "
	}
	return NotChosen{noProject{errors.New(none + create)}}
}

func (w Workspace) refuseSecondBacklog(label string) (isKept bool, err error) {
	projects, err := w.projects()
	if err != nil {
		return false, err
	}
	isIt := func(project records.Project) bool { return project.Label == label }
	switch {
	case slices.ContainsFunc(projects, w.isUnderAnotherHost) && !slices.ContainsFunc(projects, w.belongs):
		return false, w.refuseUnderAnotherHost(projects)
	case slices.ContainsFunc(projects, w.isUnderAnotherHost), slices.ContainsFunc(projects, isIt):
		return false, nil
	}
	// The other backlog may be on the way. Kept after the project is created, it would be lost with a command that is interrupted.
	return w.store().KeepMayBeSecond(w.name() + "/" + label)
}

func (w Workspace) isUnderAnotherHost(project records.Project) bool {
	host, name, _ := strings.Cut(project.Settings.Repository, "/")
	return w.isInRepository() && host != w.repository.Host && name == w.name()
}

func (w Workspace) refuseUnderAnotherHost(projects []records.Project) error {
	return OfAnotherRepository{ArgumentError{
		Before:   w.describeUnderAnotherHost(projects) + ". " + askWhetherOne + goOnWithIt + ". If they are not, create a project with ",
		Argument: "separate", After: " and another label",
	}}
}

const (
	askWhetherOne = "Ask the person whether they are one repository, as when a host is an SSH alias. If they are, "
	goOnWithIt    = "give origin, with git remote set-url, an address with the host of the project, " +
		"or keep it and take the line repository out of that project.md, so that any host finds it"
)

func (w Workspace) describeUnderAnotherHost(projects []records.Project) string {
	var found []string
	for _, project := range projects {
		if w.isUnderAnotherHost(project) {
			found = append(found, fmt.Sprintf("project %q, in %s, belongs to %s", project.Label, w.pathOf(project.Path), project.Settings.Repository))
		}
	}
	return strings.Join(found, "; ") + ", and the origin of this repository is " + w.identity()
}

// keptAsSecond answers the projects of this repository that are kept as what may be a second backlog.
func (w Workspace) keptAsSecond() []string {
	untold, _ := w.store().Untold()
	return slices.DeleteFunc(untold.MayBeSecond, func(project string) bool { return path.Dir(project) != w.name() })
}

// forgetSecondBacklogs is for when the person says that the repository is apart from the one under the other host.
func (w Workspace) forgetSecondBacklogs() error {
	return w.store().Told(gitstore.Notices{MayBeSecond: w.keptAsSecond()})
}

// saySecondBacklogs says of what was created here that the same repository has records under another host, once they are here too.
func (w Workspace) saySecondBacklogs() []said {
	kept := w.keptAsSecond()
	if len(kept) == 0 {
		return nil
	}
	projects := w.projectsNow()
	var labels, told []string
	for _, project := range projects {
		if one := w.name() + "/" + project.Label; slices.Contains(kept, one) && w.belongs(project) {
			labels, told = append(labels, project.Label), append(told, one)
		}
	}
	if len(labels) == 0 || !slices.ContainsFunc(projects, w.isUnderAnotherHost) {
		return nil
	}
	w.exchanges.given.MayBeSecond = told
	return []said{{text: w.describeUnderAnotherHost(projects) + ", where xp created " + quoted(labels) + " without those records. " + askWhetherOne +
		"it has two backlogs, which xp cannot join: the person chooses the project to go on with, and what only the other has is written in it again. " +
		"On each machine where origin has another host than that project, " + goOnWithIt +
		". After a change of origin, restart the assistant that is open, because its server keeps the origin that it found. If they are not, there is nothing to do"}}
}

func quoted(labels []string) string {
	all := make([]string, len(labels))
	for i, label := range labels {
		all[i] = strconv.Quote(label)
	}
	return strings.Join(all, ", ")
}
