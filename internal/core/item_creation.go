package core

import (
	"fmt"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// NewItem holds what a story, a spike or a bug is created with; the number is given by xp.
type NewItem struct {
	Project   string
	Iteration string
	Title     string
	Points    int
	TimeBox   string
	Theme     string
	Origin    string
	// It is written only when given, and without it an item is of normal priority.
	Priority           string
	DependsOn          []string
	AcceptanceCriteria string
	Evidence           string
	Uncertainties      string
}

func (w Workspace) CreateStory(request NewItem) (Item, error) {
	err := refuseMissing(storyType, [][2]string{{"title", request.Title}, {"acceptance_criteria", request.AcceptanceCriteria}})
	if err != nil {
		return Item{}, err
	}
	if err := refuseNotSaid("", request.AcceptanceCriteria); err != nil {
		return Item{}, err
	}
	return w.createItem(request, func(project records.Project, iteration int, dependsOn []int) (records.File, error) {
		return project.NewStory(records.NewStory{
			Iteration: iteration, Title: request.Title, Points: request.Points, Theme: request.Theme, Origin: request.Origin,
			Priority: request.Priority, DependsOn: dependsOn, CreatedAt: now(), AcceptanceCriteria: request.AcceptanceCriteria,
		})
	})
}

func (w Workspace) CreateSpike(request NewItem) (Item, error) {
	err := refuseMissing(spikeType, [][2]string{
		{"title", request.Title}, {"uncertainties", request.Uncertainties}, {"time_box", request.TimeBox},
	})
	if err != nil {
		return Item{}, err
	}
	return w.createItem(request, func(project records.Project, iteration int, dependsOn []int) (records.File, error) {
		return project.NewSpike(records.NewSpike{
			Iteration: iteration, Title: request.Title, TimeBox: request.TimeBox, Theme: request.Theme, Origin: request.Origin,
			Priority: request.Priority, DependsOn: dependsOn, CreatedAt: now(), Uncertainties: request.Uncertainties,
		})
	})
}

const neededEvidence = "what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected"

func (w Workspace) CreateBug(request NewItem) (Item, error) {
	if err := refuseMissing(bugType, [][2]string{{"title", request.Title}}); err != nil {
		return Item{}, err
	}
	if strings.TrimSpace(request.Evidence) == "" {
		return Item{}, fmt.Errorf("%w: %s", refuseMissing(bugType, [][2]string{{evidenceField, ""}}), neededEvidence)
	}
	if err := refuseNotSaid("", request.AcceptanceCriteria); err != nil {
		return Item{}, err
	}
	return w.createItem(request, func(project records.Project, iteration int, dependsOn []int) (records.File, error) {
		return project.NewBug(records.NewBug{
			Iteration: iteration, Title: request.Title, Theme: request.Theme, Origin: request.Origin,
			Priority: request.Priority, DependsOn: dependsOn, CreatedAt: now(), Evidence: request.Evidence, AcceptanceCriteria: request.AcceptanceCriteria,
		})
	})
}

func refuseMissing(recordType string, fields [][2]string) error {
	for _, field := range fields {
		if field[1] == "" {
			return fmt.Errorf("the %s is missing the field %q", recordType, field[0])
		}
	}
	return nil
}

func (w Workspace) createItem(request NewItem, create func(records.Project, int, []int) (records.File, error)) (item Item, err error) {
	iteration, err := parseIterationNumber(request.Iteration)
	if err != nil {
		return Item{}, err
	}
	dependsOn, err := parseItemNumbers(request.DependsOn)
	if err != nil {
		return Item{}, err
	}
	var created records.File
	err = w.write(request.Project, named{items: request.DependsOn, iterations: []string{request.Iteration}}, func(d *draft) error {
		if _, err := findOpenIteration(d.project, iteration, onlyToAnOpenIteration); err != nil {
			return err
		}
		if created, err = create(d.project, iteration, dependsOn); err != nil {
			return ofWhatWasGiven(err)
		}
		d.change.Files = append(d.change.Files, created)
		d.says(created.Path, "created")
		return nil
	}, func(project records.Project, now newNumbers) error {
		for _, held := range allItems(project) {
			if held.Path == created.Path && item.Number == 0 || item.Number != 0 && held.Number == now.ofItem(item.Number) {
				item, err = w.answerItem(project, held)
				return err
			}
		}
		return fmt.Errorf("%s was written and is not there any more", w.pathOf(created.Path))
	})
	return item, err
}
