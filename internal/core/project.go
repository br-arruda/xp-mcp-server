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
	// The folder whose default project it is now.
	DefaultOf string `json:"default_of"`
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
func RefuseNewProject(workingDir, organization string, request NewProject) error {
	if err := refuseLabel(request.Label); err != nil {
		return err
	}
	read, err := readConfig()
	if err != nil {
		return err
	}
	if err := read.RefuseRecordsOfBefore(); err != nil {
		return err
	}
	git, err := FindProgram("git")
	if err != nil || git.Err() != nil {
		return err
	}
	here, err := findFolder(workingDir)
	if err != nil {
		return err
	}
	w := Workspace{repository: here.repository, outside: here.outside, unnamed: here.unnamed, byDefault: readDefault(here), config: read}
	if w.organization, err = w.findOrganization(organization); err != nil {
		return err
	}
	return w.refusePlace(request)
}

// NotConfirmed refuses a project whose documents would be in no repository of code, when nobody said that they are to be in none.
type NotConfirmed struct {
	error
	Folder string
}

func (n NotConfirmed) Unwrap() error { return n.error }

// refusePlace is of where the project would be created.
func (w Workspace) refusePlace(request NewProject) error {
	const argument = "no_repository"
	if request.NoRepository {
		return nil
	}
	if w.outside == nil || w.config.CreateWithoutRepository {
		return w.refuseCheckoutOfAnother()
	}
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	return NotConfirmed{ArgumentError{
		Before: w.outside.Error() + ", so the documents of the project would live among the records, and not in a repository of code, and nothing was created; " +
			"to have them in a repository, with or without a remote, run git init there first; to have them among the records, ask the person, and only with their yes give ",
		Argument: argument, After: ", or write create-without-repository = true in " + config.File(home) + ", which says yes for every project of this machine",
	}, w.byDefault.folder}
}

// A project created from the checkout of another organization would not be found again from there.
func (w Workspace) refuseCheckoutOfAnother() error {
	of := w.repository.Organization
	if !w.hasIdentity() || w.organization == of {
		return nil
	}
	return ArgumentError{
		Before: fmt.Sprintf("this checkout is of the organization %q, and not of %q, so nothing was created; create the project in a checkout of %[2]q, or give ",
			of, w.organization),
		Argument: "organization", After: fmt.Sprintf(" with %q for one of %[1]q", of),
	}
}

type NewProject struct {
	Label string
	// The repository is not the one of the same name whose records are here under another host.
	Separate bool
	// The documents are to be among the records, and in no repository of code, also where there is one.
	NoRepository bool
}

func (w Workspace) CreateProject(request NewProject) (Project, error) {
	label := request.Label
	if err := refuseLabel(label); err != nil {
		return Project{}, err
	}
	if w.organization == "" {
		return Project{}, errNotOpened
	}
	if err := w.refusePlace(request); err != nil {
		return Project{}, err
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
	switch {
	case request.Separate:
		err = w.forgetSecondBacklogs()
	case !request.NoRepository:
		isKept, err = w.refuseSecondBacklog(label)
	}
	if err != nil {
		return Project{}, err
	}
	err = w.store().Create(label, func(tree fs.FS) (gitstore.Change, error) {
		if isProject(tree, label) {
			return gitstore.Change{}, w.refuseLabelTaken(readWithItems(tree, label))
		}
		repository := ""
		var storage map[string]records.Destination
		switch {
		case request.NoRepository || w.outside != nil:
			storage = storedLocally()
		case w.hasIdentity():
			repository = w.identity()
		}
		file, err := records.NewProject(label, repository, storage)
		// A document of the project among the records may have the name and the depth of the settings of a project of before,
		// and would be taken for them in records that do not say their model.
		model := records.ModelMark{Version: records.LastModel, Release: release}
		return gitstore.Change{Message: label + ": created", Files: []records.File{file}, Model: model}, err
	}, func(fs.FS) error { return nil })
	if err != nil && isKept {
		err = errors.Join(err, w.store().Told(gitstore.Notices{MayBeSecond: []string{w.name() + "/" + label}}))
	}
	if err != nil {
		return Project{}, err
	}
	w.exchange()
	if err := w.keepDefault(label); err != nil {
		return Project{}, fmt.Errorf("project %q was created, and is not the default of %s: %w", label, w.byDefault.folder, err)
	}
	return Project{Label: label, Path: w.pathOf(label), DefaultOf: w.byDefault.folder}, nil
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
	found, err := w.projects("")
	for _, project := range found {
		listed := ListedProject{Label: project.Label, Problems: w.problemsOfSettings(project)}
		if err := w.refuseHost(project); err != nil {
			listed.Problems = append(listed.Problems, err.Error())
		}
		projects.Projects = append(projects.Projects, listed)
	}
	return projects, err
}

// projects answers the one of the label, if it is there, or, with none, all of them.
func (w Workspace) projects(label string) (projects []records.Project, err error) {
	err = w.toRead().Read(func(tree fs.FS) error {
		if label != "" {
			if isProject(tree, label) {
				projects = []records.Project{readWithItems(tree, label)}
			}
			return nil
		}
		projects, err = listProjects(tree)
		return err
	})
	return projects, refusedForModel(err)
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
			projects = append(projects, readWithItems(tree, entry.Name()))
		}
	}
	return projects, nil
}

// The items say which repositories the project touches. A folder that cannot be read whole still has its settings.
func readWithItems(tree fs.FS, label string) records.Project {
	project, err := records.Read(tree, label)
	if err != nil {
		return records.ReadProject(tree, label)
	}
	return project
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
	isDefault := w.byDefault.err == nil && w.byDefault.names(w.organization, project.Label)
	if w.belongs(project) || isDefault && project.Settings.Repository == "" {
		return nil
	}
	touches := "no repository"
	if all := project.Repositories(); len(all) > 0 {
		touches = strings.Join(all, ", ")
	}
	if w.hasIdentity() {
		touches += ", and not of " + w.identity()
	}
	refusal := fmt.Sprintf("there is already a project %q, of %s; a label is of one project in its organization, so give another", project.Label, touches)
	if project.Settings.Repository == "" {
		refusal += ", or run xp use " + project.Label + " if it is the one of this folder"
	}
	return OfAnotherRepository{errors.New(refusal)}
}

// refuseHost lets the other repositories pass, but for one that may be this one under another host: two backlogs of one repository
// would grow apart.
func (w Workspace) refuseHost(project records.Project) error {
	if !w.isUnderAnotherHost(project) {
		return nil
	}
	return OfAnotherRepository{fmt.Errorf("project %q belongs to the repository %s, not to %s", project.Label, w.underAnotherHost(project), w.identity())}
}

func (w Workspace) belongs(project records.Project) bool {
	return w.hasIdentity() && slices.Contains(project.Repositories(), w.identity())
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
	projects, err := w.projects(label)
	if err != nil {
		return "", err
	}
	if label != "" {
		if len(projects) == 0 {
			return "", unknownProject{fmt.Errorf("project %q does not exist in the organization %q; its records would be in %s", label, w.organization, w.pathOf(label))}
		}
		if w.isUnderAnotherHost(projects[0]) {
			return "", w.refuseUnderAnotherHost(projects)
		}
		return label, nil
	}
	switch labels := labelsOf(projects, w.belongs); len(labels) {
	case 0:
		return "", w.refuseWithoutProject(projects)
	case 1:
		return labels[0], nil
	default:
		return "", NotChosen{ArgumentError{Before: "there is more than one project in this repository; give ", Argument: "project",
			After: ", with one of " + quoted(labels) + OrUse}}
	}
}

// OrUse ends the refusals of a command that names no project.
const OrUse = ", or set the one of this folder with xp use <project>"

type noProject struct{ error }

func (n noProject) Unwrap() error { return n.error }

func (w Workspace) refuseWithoutProject(others []records.Project) error {
	const create = "create one"
	none := "there is no project of this repository"
	if !w.hasIdentity() {
		none = w.whyNoIdentity() + ", so it tells no project"
	}
	none += fmt.Sprintf(" in the records of the organization %q, which are in %s; ", w.organization, w.pathOf(""))
	named := labelsOf(others, func(project records.Project) bool { return !w.isUnderAnotherHost(project) })
	switch {
	case w.mayLackWhatIsRemote():
		return NotChosen{noProject{errors.New(none + "create one only after what is on the remote is here")}}
	case slices.ContainsFunc(others, w.isUnderAnotherHost):
		return w.refuseUnderAnotherHost(others)
	case len(named) > 0:
		return NotChosen{noProject{ArgumentError{Before: none + "give ", Argument: "project", After: ", with one of " + quoted(named) + OrUse + ", or " + create}}}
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
	if !w.hasIdentity() {
		return false, nil
	}
	projects, err := w.projects("")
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
	return w.hasIdentity() && !w.belongs(project) && w.underAnotherHost(project) != ""
}

// underAnotherHost answers the repository of the project that has the name of this one, whatever its host.
func (w Workspace) underAnotherHost(project records.Project) string {
	for _, repository := range project.Repositories() {
		if _, name, _ := strings.Cut(repository, "/"); name == w.name() {
			return repository
		}
	}
	return ""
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
		"or keep it and correct the host where that project.md, or an item of the project, names the repository"
)

func (w Workspace) describeUnderAnotherHost(projects []records.Project) string {
	var found []string
	for _, project := range projects {
		if w.isUnderAnotherHost(project) {
			found = append(found, fmt.Sprintf("project %q, in %s, belongs to %s", project.Label, w.pathOf(project.Path), w.underAnotherHost(project)))
		}
	}
	return strings.Join(found, "; ") + ", and the origin of this repository is " + w.identity()
}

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
