package main

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// itemForm asks for the fields of a new item. What it takes, and why not, is for the rules of the core.
type itemForm struct {
	itemType string
	rules    core.ItemRules
	asked    *core.NewItem
	// What was asked for before the person answered anything.
	opened core.NewItem
	// The ones that exist, for the fields whose answers are among them.
	iterations, items []huh.Option[string]
	// Why a value that was given is not among the ones to choose.
	refused map[string]string
	draft   func() (string, error)
}

// askItem answers the item that the person saw whole and confirmed.
func (p *person) askItem(workspace core.Workspace, itemType string, given core.NewItem) (core.NewItem, error) {
	rules, err := workspace.RulesOfNew(itemType, given.Project)
	if err != nil {
		return core.NewItem{}, err
	}
	form := itemForm{itemType: itemType, rules: rules, asked: &given, refused: map[string]string{}, draft: func() (string, error) {
		return workspace.NewDraft(rules.Project(), "new "+itemType)
	}}
	if err := form.readChoices(workspace); err != nil {
		return core.NewItem{}, err
	}
	for {
		if err := p.answer(form.whole(), form.hasChanged); err != nil {
			return core.NewItem{}, err
		}
		item, err := rules.Preview(given)
		if err != nil {
			return core.NewItem{}, err
		}
		var shown strings.Builder
		if err := writeItem(&shown, item); err != nil {
			return core.NewItem{}, err
		}
		if _, err := fmt.Fprintf(p.out, "\n%s\n", visible(shown.String())); err != nil {
			return core.NewItem{}, err
		}
		const create, change, giveUp = "create", "change", "give up"
		decision := create
		if err := p.answer(huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Create this "+itemType+"?").Options(
			huh.NewOption("Create it", create), huh.NewOption("Change something", change), huh.NewOption("Give up", giveUp),
		).Value(&decision))), form.hasChanged); err != nil {
			return core.NewItem{}, err
		}
		switch decision {
		case create:
			return given, nil
		case giveUp:
			return core.NewItem{}, errGaveUp
		}
	}
}

// readChoices leaves in the fields with fixed values only what is among the ones to choose.
func (f *itemForm) readChoices(workspace core.Workspace) error {
	backlog, err := workspace.ReadBacklog(f.rules.Project())
	if err != nil {
		return err
	}
	isWorkedOn := func(iteration core.BacklogIteration) bool { return len(iteration.InProgress) > 0 }
	slices.SortStableFunc(backlog.Iterations, func(a, b core.BacklogIteration) int {
		return cmp.Compare(strconv.FormatBool(isWorkedOn(b)), strconv.FormatBool(isWorkedOn(a)))
	})
	for _, iteration := range backlog.Iterations {
		f.iterations = append(f.iterations, numbered(iteration.Number, iteration.Title))
		for _, item := range iteration.Items() {
			f.items = append(f.items, numbered(item.Number, item.Title))
		}
	}
	if given := f.asked.Iteration; given != "" {
		item := f.check("iteration", func(n *core.NewItem) { n.Iteration = given })
		f.asked.Iteration = strconv.Itoa(item.Iteration)
	}
	if f.asked.Iteration == "" || f.refused["iteration"] != "" {
		f.asked.Iteration = f.iterations[0].Value
	}
	if f.check("priority", func(n *core.NewItem) { n.Priority = f.asked.Priority }); f.refused["priority"] != "" {
		f.asked.Priority = ""
	}
	if f.check("points", func(n *core.NewItem) { n.Points = f.asked.Points }); f.refused["points"] != "" {
		f.asked.Points = 0
	}
	given := f.asked.DependsOn
	f.asked.DependsOn = nil
	for _, one := range given {
		for _, number := range f.check("depends_on", func(n *core.NewItem) { n.DependsOn = []string{one} }).DependsOn {
			f.dependOn(workspace, number)
		}
	}
	f.opened = *f.asked
	return nil
}

// dependOn also takes what is done or does not exist yet, as the rules do.
func (f *itemForm) dependOn(workspace core.Workspace, number int) {
	value := strconv.Itoa(number)
	f.asked.DependsOn = append(f.asked.DependsOn, value)
	if slices.ContainsFunc(f.items, func(one huh.Option[string]) bool { return one.Value == value }) {
		return
	}
	title := "not in the records yet"
	if item, err := workspace.ReadItem(core.ItemName{Project: f.rules.Project(), Number: value}); err == nil {
		title = item.Title
	}
	// First, so that it is seen without going through the others.
	f.items = slices.Insert(f.items, 0, numbered(number, title))
}

func (f *itemForm) check(field string, set func(*core.NewItem)) core.Item {
	item, err := f.rules.Check(set)
	if err != nil {
		f.refused[field] = visibleInALine(err.Error())
	}
	return item
}

func numbered(number int, title string) huh.Option[string] {
	return huh.NewOption(fmt.Sprintf("%d: %s", number, visibleInALine(title)), strconv.Itoa(number))
}

// whole has what is needed in its first page, and in the second what can be left as it is.
func (f *itemForm) whole() *huh.Form {
	needed := core.NewItem{}.Missing(f.itemType)
	optional := []string{"priority", "points", "depends_on", "acceptance_criteria", "theme", "origin"}
	optional = slices.DeleteFunc(optional, func(name string) bool {
		return slices.Contains(needed, name) || name == "points" && f.itemType != "story" ||
			name == "acceptance_criteria" && f.itemType != "bug" || name == "depends_on" && len(f.items) == 0
	})
	group := func(title string, names []string) *huh.Group {
		var fields []huh.Field
		var refused []string
		for _, name := range names {
			fields = append(fields, f.field(name))
			if why := f.refused[name]; why != "" {
				refused = append(refused, why)
			}
		}
		return huh.NewGroup(fields...).Title(title).Description(strings.Join(refused, "\n"))
	}
	return huh.NewForm(group("New "+f.itemType, needed), group("New "+f.itemType+": optional", optional))
}

func (f *itemForm) field(name string) huh.Field {
	switch name {
	case "title":
		return f.line("Title", "", func(n *core.NewItem) *string { return &n.Title })
	case "time_box":
		return f.line("Time box", "How long it may take, such as 2h or 30min", func(n *core.NewItem) *string { return &n.TimeBox })
	case "theme":
		return f.line("Theme", "", func(n *core.NewItem) *string { return &n.Theme })
	case "origin":
		return f.line("Origin", "Where it came from", func(n *core.NewItem) *string { return &n.Origin })
	case "acceptance_criteria":
		return f.lines("Acceptance criteria", "One in each line, after a hyphen", func(n *core.NewItem) *string { return &n.AcceptanceCriteria })
	case "evidence":
		return f.lines("Evidence", "What was seen, with the secrets taken out, where, and what was expected", func(n *core.NewItem) *string { return &n.Evidence })
	case "uncertainties":
		return f.lines("Uncertainties", "What the spike answers", func(n *core.NewItem) *string { return &n.Uncertainties })
	case "iteration":
		return huh.NewSelect[string]().Title("Iteration").Options(f.iterations...).Height(heightOf(f.iterations)).
			Value(&f.asked.Iteration).Validate(func(value string) error { return f.refuse(func(n *core.NewItem) { n.Iteration = value }) })
	case "priority":
		priorities := huh.NewOptions(core.Priorities...)
		if f.opened.Priority != core.NormalPriority {
			// As without questions, only who gives it has it written.
			priorities[slices.Index(core.Priorities, core.NormalPriority)].Value = ""
		}
		return huh.NewSelect[string]().Title("Priority").Options(priorities...).Inline(true).Value(&f.asked.Priority)
	case "points":
		scale := []huh.Option[int]{huh.NewOption("not estimated", 0)}
		for _, points := range core.StoryPoints {
			scale = append(scale, huh.NewOption(strconv.Itoa(points), points))
		}
		return huh.NewSelect[int]().Title("Points").Options(scale...).Inline(true).Value(&f.asked.Points)
	}
	return huh.NewMultiSelect[string]().Title("Depends on").Options(f.items...).Height(heightOf(f.items)).
		Value(&f.asked.DependsOn)
}

// heightOf has a line for the title, and for the options the ones they take in a narrow terminal, up to some.
func heightOf(options []huh.Option[string]) int {
	const narrow, most = 34, 6
	lines := 0
	for _, option := range options {
		lines += 1 + lipgloss.Width(option.Key)/narrow
	}
	return 1 + min(lines, most)
}

func (f *itemForm) hasChanged() bool {
	asked, opened := *f.asked, f.opened
	haveTheSame := slices.Equal(slices.Sorted(slices.Values(asked.DependsOn)), slices.Sorted(slices.Values(opened.DependsOn)))
	asked.DependsOn, opened.DependsOn = nil, nil
	return !haveTheSame || !reflect.DeepEqual(asked, opened)
}

type fieldOf func(*core.NewItem) *string

func (f *itemForm) refuse(set func(*core.NewItem)) error {
	_, err := f.rules.Check(set)
	return err
}

func (f *itemForm) accepts(of fieldOf, text *fieldText) func(string) error {
	return func(shown string) error { return f.refuse(func(n *core.NewItem) { *of(n) = text.behind(shown) }) }
}

func (f *itemForm) line(title, description string, of fieldOf) huh.Field {
	text := keep(of(f.asked), shownInALine)
	return huh.NewInput().Title(title).Description(description).Accessor(text).Validate(f.accepts(of, text))
}

func (f *itemForm) lines(title, description string, of fieldOf) huh.Field {
	text := keep(of(f.asked), shownInLines)
	return &editableText{
		Text: huh.NewText().Title(title).Description(description + "; Tab goes on").Lines(5).ExternalEditor(hasEditor()).Accessor(text).Validate(f.accepts(of, text)),
		text: text, named: "the text of the new " + f.itemType, draft: f.draft,
	}
}
