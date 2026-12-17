package core

import (
	"io/fs"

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
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		check.Project = project.Label
		check.Problems = append(check.Problems, w.problems(project.ToCorrect())...)
		check.Proposals = textsOf(proposalsOf(project))
		check.IsUnjudged = len(project.Problems) > 0
		return nil
	})
	return check, err
}
