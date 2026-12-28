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
	Marks  Marks
}

var changeableFields = map[string][]string{
	storyType: {"title", "acceptance_criteria", "points", "priority", "depends_on", "needs_refinement", "blocked", "tags", "origin", "decisions", "result"},
	bugType:   {"title", "evidence", "findings", "acceptance_criteria", "priority", "depends_on", "needs_refinement", "blocked", "tags", "origin", "decisions", "result"},
	spikeType: {"title", "uncertainties", "time_box", "code", "priority", "depends_on", "needs_refinement", "blocked", "tags", "origin", "decisions", "result"},
}

func (w Workspace) ChangeItem(change ItemChange) (Item, error) {
	name := ItemName{Project: change.Project, Number: change.Number}
	return w.writeItem(name, named{items: textsIn(change.Fields["depends_on"])}, findItem, func(d *draft, held records.Item) error {
		if err := refuseIfClosed(held); err != nil {
			return err
		}
		// The places of the criteria are those of the version that was read.
		if err := w.refuseStale(d, held, change.Version); err != nil {
			return err
		}
		fields, err := change.Marks.withMarks(held, change.Fields)
		if err != nil {
			return err
		}
		if priority, _ := fields["priority"].(string); priority != "" {
			if err := refuseInsane(held, priority); err != nil {
				return err
			}
		}
		at := now()
		edits, err := editsOf(d.project, held, fields, at)
		if err != nil {
			return err
		}
		if criteria, isGiven := change.Fields[criteriaField].(string); isGiven {
			if err := refuseNotSaid(held.AcceptanceCriteria, criteria); err != nil {
				return err
			}
		}
		d.says(held.Path, change.what())
		return d.edit(held.Path, append(edits, records.SetField("updated_at", at))...)
	})
}

func (c ItemChange) what() string {
	var what []string
	if len(c.Fields) > 0 {
		what = append(what, strings.ReplaceAll(strings.Join(slices.Sorted(maps.Keys(c.Fields)), ", "), "_", " ")+" changed")
	}
	if !c.Marks.AreNone() {
		what = append(what, c.Marks.String())
	}
	return strings.Join(what, ", ")
}

func editsOf(project records.Project, held records.Item, fields map[string]any, at string) ([]records.Edit, error) {
	itemType := held.Type
	if len(fields) == 0 {
		return nil, fmt.Errorf("give at least one field of the %s to change: %s", itemType, strings.Join(changeableFields[itemType], ", "))
	}
	var edits []records.Edit
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(changeableFields[itemType], name) {
			return nil, fmt.Errorf("the field %q of a %s is not changed here; the fields that are: %s",
				name, itemType, strings.Join(changeableFields[itemType], ", "))
		}
		if edit, isList, err := editOfList(name, fields[name]); isList {
			if err != nil {
				return nil, err
			}
			edits = append(edits, edit)
			if name == tagsField && records.TagOfTheme(held.Theme) != "" {
				edits = append(edits, records.RemoveField("theme"))
			}
			continue
		}
		text := ""
		switch value := fields[name].(type) {
		case nil:
		case string, int, float64:
			text = fmt.Sprint(value)
		case bool:
			if value {
				text = "true"
			}
		default:
			return nil, fmt.Errorf("the field %q must be one text or number, not a list or a group", name)
		}
		switch {
		case name == decisionsField:
			edits = append(edits, editsOfDecisions(text)...)
		case name == blockedField && text != "" && strings.TrimSpace(text) == "":
			return nil, ArgumentError{Before: "a block needs a reason in ", Argument: blockedField, After: ": what the item waits for; nothing at all takes the block away"}
		case slices.Contains(sectionNames, name):
			edits = append(edits, records.SetSection(name, text))
		case text == "":
			edits = append(edits, records.RemoveField(name))
			if name == blockedField {
				edits = append(edits, editOfBlockedAt(held, "", at))
			}
		case name == blockedField:
			edits = append(edits, records.SetField(name, text), editOfBlockedAt(held, text, at))
		case name == "code":
			edits = append(edits, editOfCode(project, held, text))
		default:
			edits = append(edits, records.SetField(name, text))
		}
	}
	return edits, nil
}

// editOfBlockedAt keeps the date of the first reason, also where a person took it out.
func editOfBlockedAt(held records.Item, reason, at string) records.Edit {
	switch {
	case reason == "":
		return records.RemoveField(blockedAtField)
	case held.IsBlocked() && held.BlockedAt != "":
		at = held.BlockedAt
	}
	return records.SetField(blockedAtField, at)
}

// editsOfDecisions leaves a field in the place of the section when there were none.
func editsOfDecisions(text string) []records.Edit {
	if isNone(text) {
		return []records.Edit{records.SetSection(decisionsField, ""), records.SetField(decisionsField, records.NoDecisions)}
	}
	return []records.Edit{records.RemoveField(decisionsField), records.SetSection(decisionsField, text)}
}

func isNone(decisions string) bool {
	return strings.EqualFold(strings.TrimSpace(decisions), records.NoDecisions)
}

// textsIn answers the texts of a list, and nothing for what is not one.
func textsIn(value any) []string {
	switch value := value.(type) {
	case []string:
		return value
	case []any:
		var given []string
		for _, each := range value {
			given = append(given, fmt.Sprint(each))
		}
		return given
	}
	return nil
}

func editOfList(name string, value any) (edit records.Edit, isList bool, err error) {
	switch name {
	case "depends_on":
		edit, err = editOfDependencies(value)
	case tagsField:
		edit, err = editOfTags(value)
	default:
		return records.Edit{}, false, nil
	}
	return edit, true, err
}

func editOfTags(value any) (records.Edit, error) {
	switch value.(type) {
	case nil, []string, []any:
	default:
		return records.Edit{}, fmt.Errorf("the field %q must be a list of words, such as [cli, docs]", tagsField)
	}
	tags, err := records.Tags(textsIn(value))
	if len(tags) == 0 {
		return records.RemoveField(tagsField), err
	}
	return records.SetField(tagsField, tags), err
}

func editOfDependencies(value any) (records.Edit, error) {
	switch value.(type) {
	case nil, []string, []any:
	default:
		return records.Edit{}, fmt.Errorf("the field %q must be a list of numbers of stories, spikes and bugs, such as [63, 77]", "depends_on")
	}
	numbers, err := parseItemNumbers(textsIn(value))
	if len(numbers) == 0 {
		return records.RemoveField("depends_on"), err
	}
	return records.SetField("depends_on", numbers), err
}
