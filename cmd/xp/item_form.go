package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// itemForm asks for the fields of a new item. What it takes, and why not, is for the rules of the core.
type itemForm struct {
	*person
	workspace core.Workspace
	itemType  string
	create    func(core.NewItem) (core.Item, error)
	rules     core.ItemRules
	asked     *core.NewItem
	// What was asked for before the person answered anything.
	opened core.NewItem
	// The ones that exist, for the fields whose answers are among them.
	iterations, items []huh.Option[string]
	// Why a value that was given is not among the ones to choose.
	refused map[string]string
	// The fields of the form that is shown whose search may have a text that was not chosen yet.
	searches []*searchField
	// Why the item was not created, although the person confirmed it.
	failed error
}

// createAsked creates the item that the person saw whole and confirmed.
func (p *person) createAsked(workspace core.Workspace, itemType string, given core.NewItem, create func(core.NewItem) (core.Item, error)) (created core.Item, err error) {
	form := itemForm{person: p, workspace: workspace, itemType: itemType, asked: &given, create: func(asked core.NewItem) (core.Item, error) {
		created, err = create(asked)
		return created, err
	}}
	if err := form.readChoices(); err != nil {
		return core.Item{}, err
	}
	form.opened = given
	if err := p.answer(form.questions(), form.hasChanged); err != nil {
		return core.Item{}, err
	}
	return created, nil
}

func (f *itemForm) questions() step { return step{form: f.whole(), next: f.confirmation} }

func (f *itemForm) confirmation() (step, error) {
	item, err := f.rules.Preview(*f.asked)
	if err != nil {
		return f.again(err), nil
	}
	f.failed, f.refused = nil, nil
	var markdown strings.Builder
	if err := writeItem(&markdown, item); err != nil {
		return step{}, err
	}
	shown, err := shownWith(os.Stderr, markdown.String(), backgroundWithNoQuestion)
	if err != nil {
		return step{}, err
	}
	const create, change, giveUp = "create", "change", "give up"
	decision := create
	question := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Create this "+f.itemType+"?").Options(
		huh.NewOption("Create it", create), huh.NewOption("Change something", change), huh.NewOption("Give up", giveUp),
	).Value(&decision)))
	return step{above: "\n" + shown, form: question, next: func() (step, error) {
		switch decision {
		case change:
			return f.questions(), nil
		case giveUp:
			return step{}, errGaveUp
		}
		if _, err := f.create(*f.asked); err != nil {
			return f.again(err), nil
		}
		return step{}, nil
	}}, nil
}

// again asks with the answers as they are. What refused them may have changed the choices too, and where these
// cannot be read the ones from before stay.
func (f *itemForm) again(refusal error) step {
	f.failed = refusal
	now := *f
	if err := now.readChoices(); err == nil {
		*f = now
	}
	return f.questions()
}

// readChoices leaves in the fields with fixed values only what is among the ones to choose.
func (f *itemForm) readChoices() error {
	rules, err := f.workspace.RulesOfNew(f.itemType, f.asked.Project)
	if err != nil {
		return err
	}
	f.rules, f.iterations, f.items, f.refused = rules, nil, nil, map[string]string{}
	backlog, err := f.workspace.ReadBacklog(f.rules.Project())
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
			f.items = append(f.items, numbered(item.Number, core.TitleInWords(item.Title, item.NeedsRefinement)))
		}
	}
	for _, item := range backlog.Unplanned {
		f.items = append(f.items, numbered(item.Number, core.TitleInWords(item.Title, item.NeedsRefinement)))
	}
	f.iterations = append(f.iterations, huh.NewOption("backlog: in no iteration", records.Backlog))
	if given := f.asked.Iteration; given != "" {
		item := f.check("iteration", func(n *core.NewItem) { n.Iteration = given })
		f.asked.Iteration = cmp.Or(numberOfIteration(item.Iteration), records.Backlog)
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
	tags := f.asked.Tags
	f.asked.Tags = nil
	for _, one := range tags {
		for _, tag := range f.check("tags", func(n *core.NewItem) { n.Tags = []string{one} }).Tags {
			if !slices.Contains(f.asked.Tags, tag) {
				f.asked.Tags = append(f.asked.Tags, tag)
			}
		}
	}
	given := f.asked.DependsOn
	f.asked.DependsOn = nil
	for _, one := range given {
		for _, number := range f.check("depends_on", func(n *core.NewItem) { n.DependsOn = []string{one} }).DependsOn {
			f.dependOn(number)
		}
	}
	return nil
}

// dependOn also takes what is done or does not exist yet, as the rules do.
func (f *itemForm) dependOn(number int) {
	value := strconv.Itoa(number)
	f.asked.DependsOn = append(f.asked.DependsOn, value)
	if slices.ContainsFunc(f.items, func(one huh.Option[string]) bool { return one.Value == value }) {
		return
	}
	title := "not in the records yet"
	if item, err := f.workspace.ReadItem(core.ItemName{Project: f.rules.Project(), Number: value}); err == nil {
		title = core.TitleInWords(item.Title, item.NeedsRefinement)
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
	f.searches = nil
	needed := core.NewItem{Iteration: "1"}.Missing(f.itemType)
	// The answer tells whether the others may have nothing.
	needed = slices.Insert(needed, 1, "iteration")
	optional := []string{"priority", "points", "depends_on", "acceptance_criteria", "tags", "origin"}
	optional = slices.DeleteFunc(optional, func(name string) bool {
		return slices.Contains(needed, name) || name == "points" && f.itemType != "story" ||
			name == "acceptance_criteria" && f.itemType != "bug" || name == "depends_on" && len(f.items) == 0
	})
	group := func(title string, names []string, refused ...string) *huh.Group {
		var fields []huh.Field
		for _, name := range names {
			fields = append(fields, f.field(name))
			if why := f.refused[name]; why != "" && (f.failed == nil || why != visibleInALine(f.failed.Error())) {
				refused = append(refused, why)
			}
		}
		return huh.NewGroup(fields...).Title(title).Description(strings.Join(refused, "\n"))
	}
	var failed []string
	if f.failed != nil {
		failed = []string{"Not created: " + visible(f.failed.Error())}
	}
	return huh.NewForm(group("New "+f.itemType, needed, failed...), group("New "+f.itemType+": optional", optional))
}

func (f *itemForm) field(name string) huh.Field {
	switch name {
	case "title":
		return f.line("Title", "", func(n *core.NewItem) *string { return &n.Title })
	case "time_box":
		return f.line("Time box", "How long it may take, such as 2h or 30min", func(n *core.NewItem) *string { return &n.TimeBox })
	case "tags":
		used := withChosen(huh.NewOptions(f.rules.UsedTags()...), f.asked.Tags)
		tags := newSearchField("Tags", "Words to find it by; type to search, or to add a new one", used, &f.asked.Tags)
		tags.offer = func(typed string) string { return "new: " + typed }
		tags.making = func(typed string) ([]string, error) {
			item, err := f.rules.Check(func(n *core.NewItem) { n.Tags = tagsIn(typed) })
			return item.Tags, err
		}
		f.searches = append(f.searches, tags)
		return tags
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
	items := newSearchField("Depends on", "Type a number or words of a title to search", f.items, &f.asked.DependsOn)
	items.making = f.numbersIn
	items.fullFirst = true
	items.offer = func(typed string) string {
		if numbers, err := f.numbersIn(typed); err == nil && strings.Contains(typed, ",") {
			return "all of: " + strings.Join(numbers, ", ")
		}
		return ""
	}
	f.searches = append(f.searches, items)
	return items
}

// numbersIn answers the numbers of a list, such as 2, #4, when each is of an item to choose.
func (f *itemForm) numbersIn(typed string) ([]string, error) {
	item, err := f.rules.Check(func(n *core.NewItem) { n.DependsOn = wordsIn(strings.ReplaceAll(typed, "#", "")) })
	if err != nil {
		return nil, err
	}
	var numbers []string
	for _, number := range item.DependsOn {
		value := strconv.Itoa(number)
		if !slices.ContainsFunc(f.items, func(one huh.Option[string]) bool { return one.Value == value }) {
			return nil, fmt.Errorf("no open item matches %q", value)
		}
		numbers = append(numbers, value)
	}
	if numbers == nil {
		return nil, errors.New("there is no number")
	}
	return numbers, nil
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
	return !haveTheSame || slices.ContainsFunc(f.searches, (*searchField).isSearching) || !reflect.DeepEqual(asked, opened)
}

type fieldOf func(*core.NewItem) *string

func (f *itemForm) refuse(set func(*core.NewItem)) error {
	_, err := f.rules.Check(set)
	return err
}

func (f *itemForm) accepts(of fieldOf, text *fieldText) func(string) error {
	return func(shown string) error {
		return f.refuse(func(n *core.NewItem) {
			n.Iteration, n.NeedsRefinement, *of(n) = f.asked.Iteration, f.asked.NeedsRefinement, text.behind(shown)
		})
	}
}

func (f *itemForm) line(title, description string, of fieldOf) huh.Field {
	text := keep(of(f.asked), shownInALine)
	return huh.NewInput().Title(title).Description(description).Accessor(text).Validate(f.accepts(of, text))
}

func (f *itemForm) lines(title, description string, of fieldOf) huh.Field {
	text := keep(of(f.asked), shownInLines)
	return &editableText{
		Text: huh.NewText().Title(title).Description(description + "; Tab goes on").Lines(5).ExternalEditor(hasEditor()).Accessor(text).Validate(f.accepts(of, text)),
		text: text, named: "the text of the new " + f.itemType, lend: f.lend,
		draft: func() (string, error) { return f.workspace.NewDraft(f.rules.Project(), "new "+f.itemType) },
	}
}
