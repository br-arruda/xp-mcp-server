package main

import (
	"flag"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

const (
	everyFlag     = "A"
	projectColumn = "project"
)

// source is where a list is read from: one project, or every one of the repository.
type source struct {
	project *string
	every   *bool
}

func sourceFlags(flags *flag.FlagSet) source {
	return source{projectFlag(flags), flags.Bool(everyFlag, false, "every project of this repository, with a column of the project; in JSON and YAML, projects has the answer of each. It comes before the variable and the default, and not with --project")}
}

func (s source) check() error {
	if *s.every && *s.project != "" {
		return misuse{"give only one of -" + everyFlag + " and --project"}
	}
	return nil
}

func (s source) checkSort(order sortOrder) error {
	if !*s.every && slices.ContainsFunc(order, func(c column) bool { return c.name == projectColumn }) {
		return invalidValue{"--sort " + projectColumn + " needs -" + everyFlag + ", for without it every item is of one project"}
	}
	return nil
}

// everyProject is, for a program, what each project answers alone.
type everyProject[Answer any] struct {
	Projects []Answer `json:"projects"`
}

func readEvery[Answer any](workspace core.Workspace, read func(label string) (Answer, error)) (everyProject[Answer], error) {
	every := everyProject[Answer]{}
	labels, err := workspace.Labels()
	if err != nil {
		return every, err
	}
	for _, label := range labels {
		answer, err := read(label)
		if err != nil {
			return every, err
		}
		every.Projects = append(every.Projects, answer)
	}
	return every, nil
}

// titleOfProject takes no label for a list of every project.
func titleOfProject(label string) string {
	if label == "" {
		return "Every project of this repository"
	}
	return "Project " + inline(label)
}

func inProjects(label string) string {
	if label == "" {
		return "in the projects of this repository"
	}
	return "in this project"
}

// withProjects puts first in each row the project that it is of, when the list is of every one.
func withProjects(label string, headers []string, rows [][]string, of func(row int) string) ([]string, [][]string) {
	if label != "" {
		return headers, rows
	}
	for n := range rows {
		rows[n] = slices.Insert(rows[n], 0, of(n))
	}
	return slices.Insert(headers, 0, strings.ToUpper(projectColumn)), rows
}

func (s sheet) withProjects(of func(row int) string) sheet {
	s.columns = slices.Insert(s.columns, 0, projectColumn)
	for n := range s.rows {
		s.rows[n] = slices.Insert(s.rows[n], 0, of(n))
	}
	return s
}

// itemsOfEvery answers the items of all the backlogs, each with its project.
func (o sortOrder) itemsOfEvery(backlogs []core.Backlog) (all []core.BacklogItem) {
	for _, backlog := range backlogs {
		for _, item := range o.itemsOf(backlog) {
			item.Project = backlog.Project
			all = append(all, item)
		}
	}
	o.sort(all)
	return all
}

func itemsOfEvery(projects []core.Items) (all core.Items) {
	for _, one := range projects {
		for _, item := range one.Items {
			item.Project = one.Project
			all.Items = append(all.Items, item)
		}
		all.Problems = append(all.Problems, one.Problems...)
	}
	return all
}

func deletedOfEvery(projects []core.DeletedItems) (all core.DeletedItems) {
	for _, one := range projects {
		for _, item := range one.Items {
			item.Project = one.Project
			all.Items = append(all.Items, item)
		}
	}
	return all
}

func iterationsOfEvery(projects []core.Iterations) (all core.Iterations) {
	for _, one := range projects {
		for _, iteration := range one.Iterations {
			iteration.Project = one.Project
			all.Iterations = append(all.Iterations, iteration)
		}
		all.Problems = append(all.Problems, one.Problems...)
	}
	return all
}

func criteriaOfEvery(projects []core.CriteriaLeft) (all core.CriteriaLeft) {
	for _, one := range projects {
		for _, item := range one.Items {
			item.Project = one.Project
			all.Items = append(all.Items, item)
		}
		all.Problems = append(all.Problems, one.Problems...)
	}
	return all
}
