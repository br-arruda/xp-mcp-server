package core

import (
	"errors"
	"fmt"
	"io/fs"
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
	if w.repository == (Repository{}) {
		return Project{}, errNotOpened
	}
	place := w.config.Of(w.name(), label)
	// Another host may have created it, with settings that a new one would not have, or another project of this repository,
	// also since the last look at the remote; and so may the write in course, and the command that is at the remote, which
	// are waited for.
	w = w.AsItIsHere()
	for _, looked := range w.placesOf("") {
		out := w.storeIn(looked).ExchangeNow()
		if out.Held != nil {
			return Project{}, out.Held
		}
		w.keep(looked, out)
	}
	if !request.Separate {
		if err := w.refuseSecondBacklog(); err != nil {
			return Project{}, err
		}
	}
	err := w.storeOf(label).Write(label, func(tree fs.FS) (gitstore.Change, error) {
		if isProject(tree, label) {
			return gitstore.Change{}, w.checkBelongs(records.ReadProject(tree, label))
		}
		file, err := records.NewProject(label, w.identity())
		return gitstore.Change{Message: label + ": created", Files: []records.File{file}}, err
	}, func(fs.FS) error { return nil })
	if err != nil {
		return Project{}, err
	}
	w.exchange(place)
	return Project{Label: label, Path: w.pathOf(label)}, nil
}

type Projects struct {
	Projects []ListedProject `json:"projects"`
}

type ListedProject struct {
	Label    string   `json:"label"`
	Problems []string `json:"problems,omitempty"`
}

// A project of another repository, or whose file is broken, is listed with its problem rather than
// refusing the whole list, because the person needs the labels most when one of them is wrong.
func (w Workspace) ReadProjects() (Projects, error) {
	projects := Projects{Projects: []ListedProject{}}
	if w.repository == (Repository{}) {
		return Projects{}, errNotOpened
	}
	w.refresh(w.placesOf(""))
	found, err := w.projectsIn(w.config.AllOf(w.name()))
	for _, project := range found {
		listed := ListedProject{Label: project.Label, Problems: w.problems(project.Problems)}
		if err := w.checkBelongs(project); err != nil {
			listed.Problems = append(listed.Problems, err.Error())
		}
		projects.Projects = append(projects.Projects, listed)
	}
	return projects, err
}

// A project left in a repository where the configuration does not look for it is as none: its label
// would name the one that is where it says.
func (w Workspace) projectsIn(places []config.Place) ([]records.Project, error) {
	var projects []records.Project
	for _, place := range places {
		err := w.toRead(place).Read(func(tree fs.FS) error {
			found, err := listProjects(tree)
			projects = append(projects, slices.DeleteFunc(found, func(project records.Project) bool {
				return w.config.Of(w.name(), project.Label) != place
			})...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(projects, func(a, b records.Project) int { return strings.Compare(a.Label, b.Label) })
	return projects, nil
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

// A project whose file does not say its repository, as one written by hand, belongs where it is.
func (w Workspace) checkBelongs(project records.Project) error {
	if recorded := project.Settings.Repository; recorded != "" && recorded != w.identity() {
		return OfAnotherRepository{fmt.Errorf("project %q belongs to the repository %s, not to %s", project.Label, recorded, w.identity())}
	}
	return nil
}

func (w Workspace) chooseProject(label string) (string, error) {
	places := w.placesOf(label)
	projects, err := w.projectsIn(places)
	if err != nil {
		return "", err
	}
	if label != "" {
		n := slices.IndexFunc(projects, func(project records.Project) bool { return project.Label == label })
		if n < 0 {
			return "", fmt.Errorf("project %q does not exist in this repository; its records would be in %s", label, w.pathOf(label))
		}
		return label, w.checkBelongs(projects[n])
	}
	var labels []string
	for _, project := range projects {
		if w.checkBelongs(project) == nil {
			labels = append(labels, project.Label)
		}
	}
	switch len(labels) {
	case 0:
		return "", w.refuseWithoutProject(places, projects)
	case 1:
		return labels[0], nil
	default:
		return "", fmt.Errorf("there is more than one project in this repository; give the label of one of %s", quoted(labels))
	}
}

type noProject struct{ error }

func (w Workspace) refuseWithoutProject(places []config.Place, others []records.Project) error {
	var folders []string
	for _, place := range places {
		folders = append(folders, w.storeIn(place).Path())
	}
	next := "create one first"
	switch {
	case slices.ContainsFunc(places, w.mayLackWhatIsRemote):
		next = "create one only after what is on the remote is here"
	case slices.ContainsFunc(others, w.isUnderAnotherHost):
		return w.refuseUnderAnotherHost(others)
	case slices.ContainsFunc(places, func(place config.Place) bool { return place.Remote == "" }):
		home, err := userhome.Folder()
		if err != nil {
			return err
		}
		next = "if another machine has the records, bring them by naming their remote in " + config.File(home) +
			", as https://github.com/br-arruda/xp-mcp-server#two-machines explains; otherwise create one"
	}
	return noProject{fmt.Errorf("there is no project in this repository, whose records would be in %s; %s", strings.Join(folders, " or "), next)}
}

func (w Workspace) refuseSecondBacklog() error {
	projects, err := w.projectsIn(w.placesOf(""))
	if err != nil {
		return err
	}
	belongs := func(project records.Project) bool { return w.checkBelongs(project) == nil }
	if slices.ContainsFunc(projects, belongs) || !slices.ContainsFunc(projects, w.isUnderAnotherHost) {
		return nil
	}
	return w.refuseUnderAnotherHost(projects)
}

func (w Workspace) isUnderAnotherHost(project records.Project) bool {
	host, name, _ := strings.Cut(project.Settings.Repository, "/")
	return host != w.repository.Host && name == w.name()
}

func (w Workspace) refuseUnderAnotherHost(projects []records.Project) error {
	var found []string
	for _, project := range projects {
		if w.isUnderAnotherHost(project) {
			found = append(found, fmt.Sprintf("project %q, in %s, belongs to %s", project.Label, w.pathOf(project.Path), project.Settings.Repository))
		}
	}
	return OfAnotherRepository{ArgumentError{
		Before: strings.Join(found, "; ") + ", and the origin of this repository is " + w.identity() +
			". Ask the person whether they are one repository, as when a host is an SSH alias. If they are, give origin, with git remote set-url, " +
			"an address with the host of the project, or keep it and take the line repository out of that project.md, so that any host finds it. " +
			"If they are not, create a project with ",
		Argument: "separate", After: " and another label",
	}}
}

func quoted(labels []string) string {
	all := make([]string, len(labels))
	for i, label := range labels {
		all[i] = strconv.Quote(label)
	}
	return strings.Join(all, ", ")
}
