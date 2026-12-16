package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type ItemChange struct {
	Project string
	Number  string
	Version string
	// Only what is given changes; an empty value takes the field away.
	Fields map[string]any
}

var changeableFields = map[string][]string{
	storyType: {"title", "acceptance_criteria", "points", "priority", "depends_on", "theme", "origin"},
	spikeType: {"title", "uncertainties", "time_box", "priority", "depends_on", "theme", "origin"},
}

func (w Workspace) ChangeItem(change ItemChange) (Item, error) {
	name := ItemName{Project: change.Project, Number: change.Number}
	return w.writeItem(name, findItem, func(d *draft, held records.Item) error {
		if err := refuseIfClosed(held); err != nil {
			return err
		}
		edits, err := editsOf(held.Type, change.Fields)
		if err != nil {
			return err
		}
		if err := w.refuseStale(d, held, change.Version); err != nil {
			return err
		}
		d.says(held.Path, strings.ReplaceAll(strings.Join(slices.Sorted(maps.Keys(change.Fields)), ", "), "_", " ")+" changed")
		return d.edit(held.Path, append(edits, records.SetField("updated_at", now()))...)
	})
}

func editsOf(itemType string, fields map[string]any) ([]records.Edit, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("give at least one field of the %s to change: %s", itemType, strings.Join(changeableFields[itemType], ", "))
	}
	var edits []records.Edit
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(changeableFields[itemType], name) {
			return nil, fmt.Errorf("the field %q of a %s is not changed here; the fields that are: %s",
				name, itemType, strings.Join(changeableFields[itemType], ", "))
		}
		if name == "depends_on" {
			edit, err := editOfDependencies(fields[name])
			if err != nil {
				return nil, err
			}
			edits = append(edits, edit)
			continue
		}
		text := ""
		switch value := fields[name].(type) {
		case nil:
		case string, int, float64:
			text = fmt.Sprint(value)
		default:
			return nil, fmt.Errorf("the field %q must be one text or number, not a list or a group", name)
		}
		switch {
		case slices.Contains(sectionNames, name):
			edits = append(edits, records.SetSection(name, text))
		case text == "":
			edits = append(edits, records.RemoveField(name))
		default:
			edits = append(edits, records.SetField(name, text))
		}
	}
	return edits, nil
}

func editOfDependencies(value any) (records.Edit, error) {
	var given []string
	switch value := value.(type) {
	case nil:
	case []string:
		given = value
	case []any:
		for _, each := range value {
			given = append(given, fmt.Sprint(each))
		}
	default:
		return records.Edit{}, fmt.Errorf("the field %q must be a list of numbers of stories and spikes, such as [63, 77]", "depends_on")
	}
	numbers, err := parseItemNumbers(given)
	if len(numbers) == 0 {
		return records.RemoveField("depends_on"), err
	}
	return records.SetField("depends_on", numbers), err
}
