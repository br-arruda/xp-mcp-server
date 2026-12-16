package core

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Project struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func (w Workspace) CreateProject(label string) (Project, error) {
	if err := ValidateProjectLabel(label); err != nil {
		return Project{}, err
	}
	if slices.Contains(reservedLabels, label) {
		return Project{}, fmt.Errorf("the project label %q is a word of the command line; a label cannot be any of: %s",
			label, strings.Join(reservedLabels, ", "))
	}
	if w.repository == (Repository{}) {
		return Project{}, errors.New("the workspace was not opened with OpenWorkspace")
	}
	err := w.store.Write(label, func(tree fs.FS) (gitstore.Change, error) {
		if isProject(tree, label) {
			return gitstore.Change{}, w.checkBelongs(records.ReadProject(tree, label))
		}
		file, err := records.NewProject(label, w.identity())
		return gitstore.Change{Message: label + ": created", Files: []records.File{file}}, err
	}, func(fs.FS) error { return nil })
	if err != nil {
		return Project{}, err
	}
	return Project{Label: label, Path: w.store.Path(label)}, nil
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
		return Projects{}, errors.New("the workspace was not opened with OpenWorkspace")
	}
	err := w.store.Read(func(tree fs.FS) error {
		found, err := listProjects(tree)
		for _, project := range found {
			listed := ListedProject{Label: project.Label, Problems: w.problems(project.Problems)}
			if err := w.checkBelongs(project); err != nil {
				listed.Problems = append(listed.Problems, err.Error())
			}
			projects.Projects = append(projects.Projects, listed)
		}
		return err
	})
	return projects, err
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

// A project whose file does not say its repository, as one written by hand, belongs where it is.
func (w Workspace) checkBelongs(project records.Project) error {
	if recorded := project.Settings.Repository; recorded != "" && recorded != w.identity() {
		return fmt.Errorf("project %q belongs to the repository %s, not to %s", project.Label, recorded, w.identity())
	}
	return nil
}

func (w Workspace) chooseProject(tree fs.FS, label string) (string, error) {
	projects, err := listProjects(tree)
	if err != nil {
		return "", err
	}
	if label != "" {
		n := slices.IndexFunc(projects, func(project records.Project) bool { return project.Label == label })
		if n < 0 {
			return "", fmt.Errorf("project %q does not exist in this repository", label)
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
		return "", errors.New("there is no open project in this repository; create one first")
	case 1:
		return labels[0], nil
	default:
		return "", fmt.Errorf("there is more than one open project in this repository; give the label of one of %s", quoted(labels))
	}
}

func quoted(labels []string) string {
	all := make([]string, len(labels))
	for i, label := range labels {
		all[i] = strconv.Quote(label)
	}
	return strings.Join(all, ", ")
}
