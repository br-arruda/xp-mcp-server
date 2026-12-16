package core

import (
	"io/fs"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Check struct {
	Project  string   `json:"project"`
	Problems []string `json:"problems"`
}

func (w Workspace) Check(project string) (Check, error) {
	check := Check{Problems: []string{}}
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		check.Project = project.Label
		check.Problems = append(check.Problems, w.problems(project.ToCorrect())...)
		return nil
	})
	return check, err
}
