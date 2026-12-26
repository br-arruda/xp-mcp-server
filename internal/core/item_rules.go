package core

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// ItemRules tell, before anything is written, what the creation of an item would refuse, with the records as they
// were when the rules were read.
type ItemRules struct {
	workspace Workspace
	itemType  string
	project   records.Project
	// It is accepted, so that one field can be checked while the others have nothing yet.
	accepted NewItem
}

func (w Workspace) RulesOfNew(itemType, project string) (rules ItemRules, err error) {
	err = w.read(project, func(project records.Project, _ fs.FS) error {
		open := slices.IndexFunc(project.Iterations, func(held records.Iteration) bool {
			_, err := findOpenIteration(project, held.Number, "")
			return err == nil
		})
		if open < 0 {
			return fmt.Errorf("there is no open iteration in project %q; create one first, with xp create iteration <title>", project.Label)
		}
		rules = ItemRules{w, itemType, project, NewItem{
			Iteration: strconv.Itoa(project.Iterations[open].Number), Title: "x", TimeBox: "x",
			AcceptanceCriteria: "x", Evidence: "x", Uncertainties: "x",
		}}
		_, err := rules.Preview(rules.accepted)
		return err
	})
	return rules, err
}

// Project answers the label of the project, which the person may have left out.
func (r ItemRules) Project() string { return r.project.Label }

// UsedTags answers the tags that the items of the project have, in alphabetical order, whatever the accents.
func (r ItemRules) UsedTags() []string {
	used := map[string]bool{}
	for _, iteration := range r.project.Iterations {
		for _, item := range iteration.Items {
			if item.Status == statusDeleted {
				continue
			}
			for _, tag := range item.Tags {
				used[tag] = true
			}
		}
	}
	return slices.SortedFunc(maps.Keys(used), func(a, b string) int { return cmp.Or(cmp.Compare(fold(a), fold(b)), cmp.Compare(a, b)) })
}

// Check refuses only what is set. The item that it answers has the numbers as xp writes them.
func (r ItemRules) Check(set func(*NewItem)) (Item, error) {
	item := r.accepted
	set(&item)
	return r.Preview(item)
}

// Preview answers the item as it would be, with no number and no file yet.
func (r ItemRules) Preview(request NewItem) (Item, error) {
	iteration, _, err := request.numbers(r.itemType)
	if err != nil {
		return Item{}, err
	}
	file, err := request.file(r.project, r.itemType)
	if err != nil {
		return Item{}, err
	}
	held := r.project.ItemWith(records.Item{Path: file.Path, Type: r.itemType, Iteration: iteration}, file.Content)
	item, err := r.workspace.answerItem(r.project, held)
	item.Sections, item.IsUnreadable = sectionsIn(r.project, file.Path, file.Content)
	item.Path, item.Version, item.Code = "", "", nil
	return item, err
}
