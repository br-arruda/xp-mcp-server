package core

import (
	"fmt"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// NewItem holds what a story, a spike or a bug is created with; the number is given by xp.
type NewItem struct {
	Project string
	// A number, or the backlog, where it goes also with none.
	Iteration string
	Title     string
	Points    int
	TimeBox   string
	// As given; xp writes them in lower case and each once.
	Tags   []string
	Origin string
	// It is written only when given, and without it an item is of normal priority.
	Priority           string
	DependsOn          []string
	NeedsRefinement    bool
	AcceptanceCriteria string
	Evidence           string
	Uncertainties      string
}

func (w Workspace) CreateStory(request NewItem) (Item, error) {
	return w.createItem(storyType, request)
}

func (w Workspace) CreateSpike(request NewItem) (Item, error) {
	return w.createItem(spikeType, request)
}

func (w Workspace) CreateBug(request NewItem) (Item, error) {
	return w.createItem(bugType, request)
}

// MissingField is what a record cannot be created without.
type MissingField struct{ recordType, field, about string }

func (m MissingField) Error() string {
	return fmt.Sprintf("the %s is missing the field %q%s", m.recordType, m.field, m.about)
}

const neededEvidence = ": what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected"

const insaneIsPlanned = "an insane item is always in an iteration"

type neededField struct{ field, value, about string }

func (n NewItem) isPlanned() bool { return n.Iteration != "" && n.Iteration != records.Backlog }

func (n NewItem) missing(itemType string) []MissingField {
	needed := []neededField{{"title", n.Title, ""}}
	switch {
	case !n.isPlanned():
		if n.Priority == insanePriority {
			needed = append(needed, neededField{"iteration", "", ": " + insaneIsPlanned})
		}
	case n.NeedsRefinement:
	case itemType == storyType:
		needed = append(needed, neededField{criteriaField, n.AcceptanceCriteria, ""})
	case itemType == spikeType:
		needed = append(needed, neededField{uncertaintiesField, n.Uncertainties, ""},
			neededField{"time_box", n.TimeBox, ""})
	case itemType == bugType:
		needed = append(needed, neededField{evidenceField, strings.TrimSpace(n.Evidence), neededEvidence})
	}
	var missing []MissingField
	for _, one := range needed {
		if one.value == "" {
			missing = append(missing, MissingField{itemType, one.field, one.about})
		}
	}
	return missing
}

// Missing answers the names of the fields that are needed and have nothing.
func (n NewItem) Missing(itemType string) []string {
	var names []string
	for _, one := range n.missing(itemType) {
		names = append(names, one.field)
	}
	return names
}

// numbers refuses what can be told without the records.
func (n NewItem) numbers(itemType string) (iteration int, dependsOn []int, err error) {
	if missing := n.missing(itemType); len(missing) > 0 {
		return 0, nil, missing[0]
	}
	if itemType != spikeType {
		if err := refuseNotSaid("", n.AcceptanceCriteria); err != nil {
			return 0, nil, err
		}
	}
	if n.Iteration != "" {
		if iteration, err = parsePlace(n.Iteration); err != nil {
			return 0, nil, err
		}
	}
	dependsOn, err = parseItemNumbers(n.DependsOn)
	return iteration, dependsOn, err
}

func (n NewItem) file(project records.Project, itemType string) (file records.File, err error) {
	iteration, dependsOn, err := n.numbers(itemType)
	if err != nil {
		return records.File{}, err
	}
	if err := refuseNotOpen(project, iteration); err != nil {
		return records.File{}, err
	}
	tags, err := records.Tags(n.Tags)
	if err != nil {
		return records.File{}, err
	}
	switch itemType {
	case storyType:
		file, err = project.NewStory(records.NewStory{
			Iteration: iteration, Title: n.Title, Points: n.Points, Tags: tags, Origin: n.Origin,
			Priority: n.Priority, DependsOn: dependsOn, NeedsRefinement: n.NeedsRefinement, CreatedAt: now(), AcceptanceCriteria: n.AcceptanceCriteria,
		})
	case spikeType:
		file, err = project.NewSpike(records.NewSpike{
			Iteration: iteration, Title: n.Title, TimeBox: n.TimeBox, Tags: tags, Origin: n.Origin,
			Priority: n.Priority, DependsOn: dependsOn, NeedsRefinement: n.NeedsRefinement, CreatedAt: now(), Uncertainties: n.Uncertainties,
		})
	case bugType:
		file, err = project.NewBug(records.NewBug{
			Iteration: iteration, Title: n.Title, Tags: tags, Origin: n.Origin,
			Priority: n.Priority, DependsOn: dependsOn, NeedsRefinement: n.NeedsRefinement, CreatedAt: now(), Evidence: n.Evidence, AcceptanceCriteria: n.AcceptanceCriteria,
		})
	}
	if err != nil {
		return records.File{}, ofWhatWasGiven(err)
	}
	return file, nil
}

func (w Workspace) createItem(itemType string, request NewItem) (item Item, err error) {
	if _, _, err := request.numbers(itemType); err != nil {
		return Item{}, err
	}
	var created records.File
	err = w.write(request.Project, named{items: request.DependsOn, iterations: []string{request.Iteration}}, func(d *draft) error {
		if created, err = request.file(d.project, itemType); err != nil {
			return err
		}
		d.change.Files = append(d.change.Files, created)
		d.says(created.Path, "created")
		return nil
	}, func(project records.Project, now newNumbers) error {
		for _, held := range allItems(project) {
			if held.Path == created.Path && item.Number == 0 || item.Number != 0 && held.Number == now.ofItem(item.Number) {
				item, err = w.answerItem(project, held)
				if held.IsUnplanned() {
					item.ToPlan = fmt.Sprintf("it is in the backlog; to plan it, xp move --iteration <number> %d, or change_item_iteration", held.Number)
				}
				return err
			}
		}
		return fmt.Errorf("%s was written and is not there any more", w.pathOf(created.Path))
	})
	return item, err
}
