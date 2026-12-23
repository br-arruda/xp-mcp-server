package core

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Check struct {
	Project  string   `json:"project"`
	Problems []string `json:"problems"`
	// What to think about in the priorities and the dependencies, which is not wrong.
	Proposals []string `json:"proposals,omitempty"`
	// A file has a problem, and so there are no proposals.
	IsUnjudged bool `json:"-"`
}

func (w Workspace) Check(project string) (Check, error) {
	check := Check{Problems: []string{}}
	err := w.read(project, func(project records.Project, tree fs.FS) error {
		check.Project = project.Label
		check.Problems = append(check.Problems, w.problems(project.ToCorrect())...)
		refused, err := w.namesThatWindowsRefuses(project.Label, tree)
		if err != nil {
			return err
		}
		check.Problems = append(check.Problems, w.problems(refused)...)
		check.Proposals = textsOf(proposalsOf(project))
		check.IsUnjudged = len(project.Problems) > 0
		return nil
	})
	return check, err
}

// namesThatWindowsRefuses tells each file or folder of the project once, by the first part of its path that Windows
// refuses, leaving out what git ignores, which goes to no other host.
func (w Workspace) namesThatWindowsRefuses(label string, tree fs.FS) ([]records.Problem, error) {
	refused := map[string]records.Problem{}
	err := fs.WalkDir(tree, label, func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.Name() == ".git" && entry.IsDir():
			return fs.SkipDir
		case entry.IsDir():
			return nil
		}
		parts := strings.Split(file, "/")
		for n, name := range parts {
			if reason := records.WindowsRefuses(name); reason != "" {
				refused[file] = records.Problem{Path: path.Join(parts[:n+1]...), Text: reason + ", so the records cannot be checked out there; rename it"}
				break
			}
		}
		return nil
	})
	if err != nil || len(refused) == 0 {
		return nil, err
	}
	ignored, err := w.storeOf(label).Ignored(slices.Collect(maps.Keys(refused)), nil)
	if err != nil {
		return nil, err
	}
	var problems []records.Problem
	for file, problem := range refused {
		if !slices.Contains(ignored, file) && !slices.Contains(problems, problem) {
			problems = append(problems, problem)
		}
	}
	slices.SortFunc(problems, func(a, b records.Problem) int { return strings.Compare(a.Path, b.Path) })
	return problems, nil
}
