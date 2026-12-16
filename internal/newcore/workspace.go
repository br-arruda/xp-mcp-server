package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Workspace struct {
	repository Repository
	store      gitstore.Store
}

func OpenWorkspace(workingDir string) (Workspace, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return Workspace{}, errors.New("HOME is not set")
	}
	repository, err := FindRepository(workingDir)
	if err != nil {
		return Workspace{}, err
	}
	store := gitstore.New(filepath.Join(home, ".local", "share", "xp"), repository.Organization+"/"+repository.Name)
	return Workspace{repository: repository, store: store}, nil
}

func (w Workspace) identity() string {
	return w.repository.Host + "/" + w.repository.Organization + "/" + w.repository.Name
}

func (w Workspace) read(label string, read func(records.Project, fs.FS) error) error {
	if w.repository == (Repository{}) {
		return errors.New("the workspace was not opened with OpenWorkspace")
	}
	return w.store.Read(func(tree fs.FS) error {
		chosen, err := w.chooseProject(tree, label)
		if err != nil {
			return err
		}
		project, err := records.Read(tree, chosen)
		if err != nil {
			return err
		}
		return read(project, tree)
	})
}

func (w Workspace) write(label string, plan func(*draft) error, answer func(records.Project) error) error {
	var chosen string
	if err := w.read(label, func(project records.Project, _ fs.FS) error {
		chosen = project.Label
		return nil
	}); err != nil {
		return err
	}
	return w.store.Write(chosen, func(tree fs.FS) (gitstore.Change, error) {
		project, err := records.Read(tree, chosen)
		if err != nil {
			return gitstore.Change{}, err
		}
		d := draft{project: project, tree: tree}
		if err := plan(&d); err != nil {
			return gitstore.Change{}, err
		}
		return d.change, nil
	}, func(tree fs.FS) error {
		project, err := records.Read(tree, chosen)
		if err != nil {
			return err
		}
		return answer(project)
	})
}

// The paths are whole, because who corrects the record opens its file.
func (w Workspace) problems(found []records.Problem) []string {
	var texts []string
	for _, problem := range found {
		problem.Path = w.store.Path(problem.Path)
		texts = append(texts, problem.Error())
	}
	return texts
}
