package core

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Backlog is kept small, for an assistant reads it at each start: what else there is to know of an item is
// in the answer of the item.
type Backlog struct {
	Project string `json:"project"`
	// The number of the item to take: the first in progress that no other host has, or else the first that
	// is ready, of what is insane, then of the bugs and only then of the others, and of those whose files have no problem.
	Next int `json:"next,omitempty"`
	// What comes of it is then its refinement, and not its code.
	NextIsRefinement bool               `json:"next_is_refinement,omitempty"`
	Iterations       []BacklogIteration `json:"iterations,omitempty"`
	// How many open items are in no iteration, and which, by their priority.
	UnplannedItems int           `json:"unplanned_items,omitempty"`
	Unplanned      []BacklogItem `json:"unplanned,omitempty"`
	// How to see the rest, when Unplanned has only the first ones.
	UnplannedCut string `json:"unplanned_cut,omitempty"`
	// The acceptance criteria that only the person can validate and that are not met, of the open items.
	WaitingValidations int `json:"waiting_validations,omitempty"`
	// Only when asked for, from the same reading as the count.
	Criteria []ItemWithCriteria `json:"criteria,omitempty"`
	Problems []string           `json:"problems,omitempty"`
}

// BacklogIteration has the items by their state, which so is said only once.
type BacklogIteration struct {
	Number    int    `json:"number"`
	Title     string `json:"title,omitempty"`
	DoneItems int    `json:"done_items"`
	IterationPoints
	InProgress []BacklogItem `json:"in_progress,omitempty"`
	Ready      []BacklogItem `json:"ready,omitempty"`
	// Also what is in progress, with its status.
	Blocked []BacklogItem `json:"blocked,omitempty"`
	Waiting []BacklogItem `json:"waiting,omitempty"`
	// What has a status that cannot be read; problems says why.
	UnknownStatus []BacklogItem `json:"unknown_status,omitempty"`
	// Those of every type, also when only one is shown.
	OpenItems int `json:"-"`
}

// Items answers those of every state, in the order in which they are to be done.
func (i BacklogIteration) Items() []BacklogItem {
	var items []BacklogItem
	for _, group := range i.Groups() {
		items = append(items, *group...)
	}
	return byUrgency(items, BacklogItem.urgency)
}

// Groups answers the items of each state apart, for who narrows or sorts them in their place.
func (i *BacklogIteration) Groups() []*[]BacklogItem {
	return []*[]BacklogItem{&i.InProgress, &i.Ready, &i.Blocked, &i.Waiting, &i.UnknownStatus}
}

func (i *BacklogIteration) add(item BacklogItem) {
	group := &i.UnknownStatus
	switch item.State {
	case statusInProgress:
		group = &i.InProgress
	case stateReady:
		group = &i.Ready
	case stateBlocked:
		group = &i.Blocked
	case stateWaiting:
		group = &i.Waiting
	}
	*group = append(*group, item)
	i.OpenItems++
}

// ItemLine is what every list has of an item.
type ItemLine struct {
	// Only where the items of several projects are together.
	Project string `json:"-"`
	Number  int    `json:"number"`
	Title   string `json:"title,omitempty"`
	// Only of an open item, and apart from the title, which has it before it only in words.
	NeedsRefinement bool `json:"needs_refinement,omitempty"`
	// What an open item depends on and is not done.
	Needs   []int    `json:"needs,omitempty"`
	Points  int      `json:"points,omitempty"`
	TimeBox string   `json:"time_box,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// Where and when only for an item in progress, for they say who has it now.
	StartedOn string `json:"started_on,omitempty"`
	StartedBy string `json:"started_by,omitempty"`
	records.Holder
	StartedAt string `json:"started_at,omitempty"`
	// Only of an open item: what it waits for outside the records, and since when.
	Blocked   string `json:"blocked,omitempty"`
	BlockedAt string `json:"blocked_at,omitempty"`
	// The status as a list for a person has it, with ready, blocked or waiting in its place; nothing, when
	// the status cannot be read.
	State string `json:"-"`
	// Only a table marks the item; the other answers have problems, which names its file.
	ToCorrect bool `json:"-"`
}

func (p plan) line(item records.Item) ItemLine {
	line := ItemLine{
		Number: item.Number, Title: item.Title, NeedsRefinement: item.IsToRefine(), Needs: p.needs(item),
		Points: item.Points, TimeBox: item.TimeBox, Tags: item.Tags, StartedBy: item.StartedBy, State: p.state(item),
		ToCorrect: p.toCorrect[item.Number],
	}
	if item.Status == statusInProgress {
		line.StartedOn, line.StartedAt, line.Holder = item.StartedOn, item.StartedAt, item.Holder
	}
	if item.IsBlocked() {
		line.Blocked, line.BlockedAt = item.Blocked, item.BlockedAt
	}
	return line
}

// HasTags tells whether the item has all the tags given, as GitHub narrows by labels.
func (l ItemLine) HasTags(given []string) bool { return hasTags(l.Tags, given) }

func hasTags(tags, given []string) bool {
	for _, tag := range given {
		if !slices.Contains(tags, records.Tag(tag)) {
			return false
		}
	}
	return true
}

type BacklogItem struct {
	ItemLine
	// Nothing for a story and for the normal priority, which most items have.
	Type     string `json:"type,omitempty"`
	Priority string `json:"priority,omitempty"`
	// Only of an item in progress that is blocked, or is in no iteration, which its group does not tell.
	Status string `json:"status,omitempty"`
	// Only a person looks at it, in the table.
	CreatedAt string `json:"-"`
	// The JSON has the item inside its iteration.
	Iteration int `json:"-"`
}

func (i BacklogItem) urgency() int { return urgencyOf(i.Type, i.Priority, i.State != "") }

func (p plan) backlogItem(item records.Item) BacklogItem {
	listed := BacklogItem{ItemLine: p.line(item), CreatedAt: item.CreatedAt, Iteration: item.Iteration}
	if item.Type != storyType {
		listed.Type = item.Type
	}
	if item.Priority != NormalPriority {
		listed.Priority = item.Priority
	}
	if (item.IsBlocked() || item.IsUnplanned()) && item.Status == statusInProgress {
		listed.Status = item.Status
	}
	return listed
}

// What is not known to be closed is listed, so that a status that cannot be read hides nothing.
func (w Workspace) ReadBacklog(project string) (Backlog, error) {
	return w.ReadBacklogWithCriteria(project, "")
}

// CutUnplanned leaves only the first items that are in no iteration, for a project may have a hundred of them.
func (b *Backlog) CutUnplanned(howToSeeAll string) {
	const most = 20
	if len(b.Unplanned) > most {
		b.Unplanned = b.Unplanned[:most]
		b.UnplannedCut = fmt.Sprintf("only the first %d are here; to see all, %s", most, howToSeeAll)
	}
}

// ReadBacklogWithCriteria answers also the criteria left: none, those of the client, or all.
func (w Workspace) ReadBacklogWithCriteria(project, criteria string) (Backlog, error) {
	if !slices.Contains([]string{"", "client", "all"}, criteria) {
		return Backlog{}, ArgumentError{Argument: "criteria", After: fmt.Sprintf(" is %q; give client or all", criteria)}
	}
	var backlog Backlog
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		backlog.Project, backlog.Problems = project.Label, w.problems(project.ToCorrect())
		plan := planOf(project)
		for _, held := range project.Iterations {
			if held.Status == statusClosed {
				continue
			}
			iteration := BacklogIteration{Number: held.Number, Title: held.Title, DoneItems: itemsIn(held, statusDone), IterationPoints: pointsOf(held)}
			for _, item := range plan.inOrder(held.Items) {
				if !slices.Contains([]string{statusDone, statusDiscarded}, item.Status) {
					iteration.add(plan.backlogItem(item))
				}
			}
			backlog.Iterations = append(backlog.Iterations, iteration)
		}
		for _, item := range byPriority(project.Backlog) {
			if !slices.Contains([]string{statusDone, statusDiscarded}, item.Status) {
				backlog.Unplanned = append(backlog.Unplanned, plan.backlogItem(item))
			}
		}
		backlog.UnplannedItems = len(backlog.Unplanned)
		backlog.Next, backlog.NextIsRefinement = nextIn(project, backlog.Iterations)
		backlog.WaitingValidations = plan.validationsWaiting(project)
		if criteria != "" {
			chosen, err := CriteriaFilter{}.choose(project)
			backlog.Criteria = plan.criteriaLeft(project, chosen, criteria == "client")
			return err
		}
		return nil
	})
	return backlog, err
}

// What cannot be read of an item may be just what it depends on.
func nextIn(project records.Project, iterations []BacklogIteration) (number int, isRefinement bool) {
	// Without the name of this host, what any host has is taken for the one of another.
	here, _ := hostName()
	var items []BacklogItem
	for _, iteration := range iterations {
		items = append(items, iteration.Items()...)
	}
	for urgency := urgentInsaneBug; urgency <= notUrgent; urgency++ {
		for _, state := range []string{statusInProgress, stateReady} {
			n := slices.IndexFunc(items, func(item BacklogItem) bool {
				return item.urgency() == urgency && item.State == state && !isElsewhere(item.StartedOn, here) &&
					len(concerning(project.Problems, ofNumber(project, item.Number))) == 0
			})
			if n >= 0 {
				return items[n].Number, items[n].NeedsRefinement
			}
		}
	}
	return 0, false
}

// isElsewhere is of another host; what nobody is known to have may be of this one.
func isElsewhere(startedOn, here string) bool { return startedOn != "" && startedOn != here }

func itemsIn(iteration records.Iteration, status string) int {
	count := 0
	for _, item := range iteration.Items {
		if item.Status == status {
			count++
		}
	}
	return count
}

func (p plan) count(iteration records.Iteration, state string) int {
	count := 0
	for _, item := range iteration.Items {
		if p.state(item) == state {
			count++
		}
	}
	return count
}

// IterationPoints is of the stories alone, for only they have points: a spike has a time box and a bug neither. The discarded
// and deleted stories are left out.
type IterationPoints struct {
	Points     int `json:"points"`
	PointsDone int `json:"points_done"`
	// So that a sum is never read as whole when it is not.
	ItemsWithoutEstimate int `json:"items_without_estimate"`
}

func pointsOf(iteration records.Iteration) IterationPoints {
	var points IterationPoints
	for _, item := range iteration.Items {
		switch {
		case item.Type != storyType || item.Status == statusDiscarded || item.Status == statusDeleted:
		case item.Points == 0:
			points.ItemsWithoutEstimate++
		case item.Status == statusDone:
			points.PointsDone += item.Points
			points.Points += item.Points
		default:
			points.Points += item.Points
		}
	}
	return points
}

type Iterations struct {
	Project    string            `json:"project"`
	Iterations []ListedIteration `json:"iterations"`
	Problems   []string          `json:"problems,omitempty"`
}

type ListedIteration struct {
	Iteration
	IterationPoints
	PendingItems    int `json:"pending_items"`
	InProgressItems int `json:"in_progress_items"`
	DoneItems       int `json:"done_items"`
	DiscardedItems  int `json:"discarded_items"`
	// They are among the pending and the in progress.
	BlockedItems int `json:"blocked_items"`
	// The open ones by their state, as a list for a person tells them apart.
	StartedItems int `json:"-"`
	ReadyItems   int `json:"-"`
	WaitingItems int `json:"-"`
}

type IterationFilter struct {
	Project string
	Status  string
	Created Days
	Closed  Days
}

func (w Workspace) ReadIterations(filter IterationFilter) (Iterations, error) {
	if filter.Status != "" && !slices.Contains(iterationStatuses, filter.Status) {
		return Iterations{}, unknownStatus(iterationType, filter.Status, iterationStatuses)
	}
	iterations := Iterations{Iterations: []ListedIteration{}}
	err := w.read(filter.Project, func(project records.Project, _ fs.FS) error {
		iterations.Project, iterations.Problems = project.Label, w.problems(project.ToCorrect())
		plan := planOf(project)
		for _, held := range project.Iterations {
			if (filter.Status == "" || held.Status == filter.Status) && filter.Created.have(held.CreatedAt) && filter.Closed.have(held.ClosedAt) {
				iterations.Iterations = append(iterations.Iterations, ListedIteration{
					Iteration: w.answerIteration("", held), IterationPoints: pointsOf(held), PendingItems: itemsIn(held, statusPending),
					InProgressItems: itemsIn(held, statusInProgress), DoneItems: itemsIn(held, statusDone),
					DiscardedItems: itemsIn(held, statusDiscarded),
					StartedItems:   plan.count(held, statusInProgress), ReadyItems: plan.count(held, stateReady),
					BlockedItems: plan.count(held, stateBlocked), WaitingItems: plan.count(held, stateWaiting),
				})
			}
		}
		return nil
	})
	return iterations, err
}

type WholeIteration struct {
	Iteration
	IterationPoints
	Items []ListedItem `json:"items"`
	// What goes in sequence and what can go in parallel, as in 78, 69 > 71, where 71 waits for both.
	Tracks []string `json:"tracks,omitempty"`
	// Those of the check that touch an item of the iteration.
	Proposals []string `json:"proposals,omitempty"`
	// A file of the project has a problem, and so there are no proposals.
	IsUnjudged bool `json:"-"`
	// One of those files is not of the iteration, and so is not in its problems.
	IsBrokenElsewhere bool     `json:"-"`
	Problems          []string `json:"problems,omitempty"`
	// Both as in an item.
	Sections     []Section `json:"-"`
	IsUnreadable bool      `json:"-"`
}

// ReadIteration answers each item with the sections asked for, if any, as ReadItems does, and then nothing of what is to
// be done.
func (w Workspace) ReadIteration(project, given, only string) (WholeIteration, error) {
	number, err := parseIterationNumber(given)
	if err != nil {
		return WholeIteration{}, err
	}
	whole := WholeIteration{}
	err = w.read(project, func(project records.Project, _ fs.FS) error {
		held, err := findIteration(project, number)
		if err != nil {
			return err
		}
		whole.Iteration, whole.IterationPoints = w.answerIteration(project.Label, held), pointsOf(held)
		plan := planOf(project)
		if whole.Items, err = w.list(project, plan.inOrder(held.Items), only); err != nil {
			return err
		}
		if only == "" {
			whole.Tracks = plan.tracksOf(project, held)
			whole.Proposals = proposalsIn(project, held)
		}
		whole.IsUnjudged = len(project.Problems) > 0
		whole.IsBrokenElsewhere = len(concerning(project.Problems, inFolder(path.Dir(held.Path)))) < len(project.Problems)
		whole.Sections, whole.IsUnreadable = sectionsOf(project, held.Path)
		whole.Problems = w.problems(concerning(project.ToCorrect(), inFolder(path.Dir(held.Path))))
		return nil
	})
	return whole, err
}

type ItemFilter struct {
	Project   string
	Type      string
	Iteration string
	Status    string
	Created   Days
	// Of what is done or discarded.
	Closed Days
	// It has all of them.
	Tags []string
	// The names of the sections to answer, with commas. With them the items are in the order in which they were done, and
	// then what is open.
	Only string
}

type Items struct {
	Project  string       `json:"project"`
	Items    []ListedItem `json:"items"`
	Problems []string     `json:"problems,omitempty"`
}

type ListedItem struct {
	ItemLine
	Type      string `json:"type"`
	Priority  string `json:"priority"`
	Iteration int    `json:"iteration,omitempty"`
	Status    string `json:"status"`
	// Only a sorted list looks at it.
	CreatedAt string `json:"-"`
	// Only of a search: where one of the words was found.
	Line string `json:"line,omitempty"`
	ChosenSections
	// Those asked for that it does not have, by the names that were given.
	MissingSections []string `json:"missing_sections,omitempty"`
	// There may be sections, and problems says what to correct.
	IsUnreadable bool `json:"is_unreadable,omitempty"`
}

func (w Workspace) ReadItems(filter ItemFilter) (Items, error) {
	if filter.Status != "" && !slices.Contains(listedStatuses, filter.Status) {
		return Items{}, unknownStatus("item", filter.Status, listedStatuses)
	}
	return w.readItems(filter, nil)
}

func (w Workspace) readItems(filter ItemFilter, words []string) (Items, error) {
	var items Items
	err := w.read(filter.Project, func(project records.Project, _ fs.FS) error {
		items.Project, items.Problems = project.Label, w.problems(project.ToCorrect())
		chosen, err := planOf(project).itemsIn(project, filter.Iteration)
		if err != nil {
			return err
		}
		chosen = slices.DeleteFunc(chosen, filter.leavesOut)
		var found []string
		if len(words) > 0 {
			chosen = slices.DeleteFunc(chosen, func(item records.Item) bool {
				line := lineWith(words, project, item)
				if line != "" {
					found = append(found, line)
				}
				return line == ""
			})
		}
		items.Items, err = w.list(project, chosen, filter.Only)
		for n, line := range found {
			items.Items[n].Line = line
		}
		return err
	})
	return items, err
}

func (f ItemFilter) leavesOut(item records.Item) bool {
	return f.Type != "" && item.Type != f.Type || f.Status != "" && !isOfStatus(item, f.Status) ||
		!f.Created.have(item.CreatedAt) || !f.Closed.have(item.ClosedAt) || !hasTags(item.Tags, f.Tags)
}

func (w Workspace) list(project records.Project, items []records.Item, only string) ([]ListedItem, error) {
	plan := planOf(project)
	if only != "" {
		items = asTheyWereDone(items)
	}
	listed := make([]ListedItem, len(items))
	for n, item := range items {
		listed[n] = ListedItem{
			ItemLine: plan.line(item), Type: item.Type, Priority: priorityOf(item), Iteration: item.Iteration, Status: item.Status, CreatedAt: item.CreatedAt,
		}
	}
	if only == "" {
		return listed, nil
	}
	return listed, w.addSections(project, items, listed, only)
}

func (w Workspace) addSections(project records.Project, items []records.Item, listed []ListedItem, only string) error {
	var all []Section
	ofItem := make([][]Section, len(items))
	for n, item := range items {
		sections, isUnreadable := sectionsOfItem(project, item)
		// A heading with nothing below it says nothing.
		ofItem[n] = slices.DeleteFunc(sections, func(section Section) bool { return section.Text == "" })
		listed[n].IsUnreadable = isUnreadable
		all = append(all, ofItem[n]...)
	}
	known := slices.Clone(all)
	for _, name := range sectionNames {
		known = append(known, Section{Name: name, Heading: project.Settings.Sections[name]})
	}
	names, err := NamesOfSections(only, known, func(name string) error {
		return fmt.Errorf("no story, spike or bug chosen has a section %q; they have %s", name, cmp.Or(Headings(all), "none"))
	})
	if err != nil {
		return err
	}
	for n := range listed {
		listed[n].ChosenSections = ChooseSections(ofItem[n], names)
		if !listed[n].IsUnreadable {
			listed[n].MissingSections = missing(names, ofItem[n])
		}
	}
	return nil
}

func missing(names []string, sections []Section) []string {
	var absent []string
	for _, name := range names {
		if !slices.ContainsFunc(sections, func(section Section) bool { return section.IsNamed(name) }) {
			absent = append(absent, name)
		}
	}
	return absent
}
