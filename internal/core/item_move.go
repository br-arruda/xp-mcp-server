package core

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type ItemMove struct {
	Project string
	// The type of all of them, when it is given.
	Type      string
	Numbers   []string
	Iteration string
}

// Moved says where the items are now, in the order in which they were named.
type Moved struct {
	Project string `json:"project"`
	// Nothing in the backlog.
	Iteration int         `json:"iteration,omitempty"`
	Moved     []MovedItem `json:"moved"`
	// What was in that place before, and stays as it was.
	AlreadyThere []MovedItem `json:"already_there,omitempty"`
}

// MovedItem has no version: who read the item before the move would take it for the one of what they read.
type MovedItem struct {
	Number int    `json:"number"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	// Another may have moved it since who asked saw it. Nothing when it came from the backlog, or was already there.
	FromIteration int      `json:"from_iteration,omitempty"`
	Problems      []string `json:"problems,omitempty"`
}

// MoveItems takes pending items to another iteration, or to the backlog: all of them, or none. It takes no version,
// because it changes nothing of what an item says, and looks at what each one is under the lock.
func (w Workspace) MoveItems(move ItemMove) (moved Moved, err error) {
	if len(move.Numbers) == 0 {
		return Moved{}, ArgumentError{Before: "a move needs ", Argument: "numbers"}
	}
	var given []records.Item
	err = w.write(move.Project, named{items: move.Numbers, iterations: []string{move.Iteration}}, func(d *draft) (err error) {
		if given, err = w.itemsToMove(d, move); err != nil {
			return err
		}
		place, err := parsePlace(move.Iteration)
		if err != nil {
			return err
		}
		return d.moveTogether(slices.DeleteFunc(slices.Clone(given), func(held records.Item) bool { return held.Iteration == place }), place)
	}, func(project records.Project, now newNumbers) error {
		place, err := parsePlace(move.Iteration)
		if err != nil {
			return err
		}
		moved = Moved{Project: project.Label, Iteration: now.ofIteration(place)}
		for _, held := range given {
			item, err := w.answerNow(project, now, ItemName{Number: strconv.Itoa(held.Number), Type: held.Type})
			if err != nil {
				return err
			}
			one := MovedItem{Number: item.Number, Type: item.Type, Title: item.Title, Problems: item.Problems}
			if held.Iteration == place {
				moved.AlreadyThere = append(moved.AlreadyThere, one)
				continue
			}
			one.FromIteration = now.ofIteration(held.Iteration)
			moved.Moved = append(moved.Moved, one)
		}
		return nil
	})
	return moved, err
}

// itemsToMove answers each item once. It looks at all of them before it refuses, so that who asked corrects all at once.
func (w Workspace) itemsToMove(d *draft, move ItemMove) (given []records.Item, err error) {
	var refused, there []string
	// What is wrong with the iteration is said of each item in the same words.
	once := func(texts []string, text string) []string {
		if slices.Contains(texts, text) {
			return texts
		}
		return append(texts, text)
	}
	for _, number := range move.Numbers {
		held, isThere, err := itemToMove(d.project, move, number)
		if _, incomplete := errors.AsType[ArgumentError](err); incomplete || err != nil && len(move.Numbers) == 1 {
			return nil, err
		}
		if err != nil {
			refused = once(refused, w.withWholePaths(err).Error())
			continue
		}
		if isThere {
			there = once(there, fmt.Sprintf("%s %d is already in %s", held.Type, held.Number, records.PlaceInWords(held.Iteration)))
		}
		if !slices.ContainsFunc(given, func(other records.Item) bool { return other.Number == held.Number }) {
			given = append(given, held)
		}
	}
	if len(refused) == 0 && len(there) == len(given) {
		refused = there
	}
	if len(refused) == 0 {
		return given, nil
	}
	if len(move.Numbers) == 1 {
		return nil, errors.New(refused[0])
	}
	return nil, errors.New("nothing was moved:\n" + strings.Join(refused, "\n"))
}

func itemToMove(project records.Project, move ItemMove, asked string) (held records.Item, isThere bool, err error) {
	held, err = findItem(project, ItemName{Number: asked, Type: move.Type})
	if err != nil {
		return held, false, err
	}
	if err := broken(project, ofNumber(project, held.Number)); err != nil {
		return held, false, err
	}
	number, misplaced := parsePlace(move.Iteration)
	if misplaced == nil && held.Iteration == number {
		return held, true, nil
	}
	if err := refuseIfClosed(held); err != nil {
		return held, false, err
	}
	if move.Iteration == "" {
		return held, false, ArgumentError{Before: "moving a " + held.Type + " needs ", Argument: "iteration"}
	}
	if misplaced != nil {
		return held, false, misplaced
	}
	if err := refuseMove(project, held, number); err != nil {
		return held, false, err
	}
	return held, false, refuseUnready(held, number)
}

func refuseMove(project records.Project, held records.Item, iteration int) error {
	// What a person or a join left in progress in the backlog has no other way out of it.
	if held.Status != statusPending && !held.IsUnplanned() {
		return fmt.Errorf("%s; only a pending %s changes iteration, because the work "+
			"started on it belongs to the iteration it was started in", strings.TrimSpace(fmt.Sprintf("%s %d is in progress %s", held.Type, held.Number, whoHas(held))), held.Type)
	}
	if iteration == 0 && held.Priority == insanePriority {
		return fmt.Errorf("%s %d is insane, and %s; give it another priority first", held.Type, held.Number, insaneIsPlanned)
	}
	return refuseNotOpen(project, iteration)
}

// refuseUnready asks of what goes to an iteration what the creation there asks.
func refuseUnready(item records.Item, iteration int) error {
	if iteration == 0 {
		return nil
	}
	missing := NewItem{
		Iteration: "x", Title: item.Title, AcceptanceCriteria: item.AcceptanceCriteria, Uncertainties: item.Uncertainties, TimeBox: item.TimeBox, Evidence: item.Evidence,
		NeedsRefinement: item.NeedsRefinement,
	}.Missing(item.Type)
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%s %d cannot go to iteration %d without %s; write what is missing first, with xp edit %[2]d, or change_item",
		item.Type, item.Number, iteration, strings.Join(missing, " and "))
}

// refuseInsane is for what stays in the backlog. What a person already wrote there by hand stops no other change of it.
func refuseInsane(held records.Item, priority string) error {
	if !held.IsUnplanned() || priority != insanePriority || held.Priority == insanePriority {
		return nil
	}
	return fmt.Errorf("%s %d is in the backlog, and %s; %s", held.Type, held.Number, insaneIsPlanned, howToPlan(held.Number))
}

func howToPlan(number int) string {
	return fmt.Sprintf("put it in one first, with xp move --iteration <number> %d, or change_item_iteration", number)
}

// The one message of many names each in a line, after the place where they are now.
func (d *draft) moveTogether(items []records.Item, iteration int) error {
	var place string
	var lines []string
	for _, held := range items {
		if err := d.edit(held.Path, records.SetField("updated_at", now())); err != nil {
			return err
		}
		if err := d.moveTo(held, iteration); err != nil {
			return err
		}
		about, line, _ := strings.Cut(d.change.Message, ": ")
		place, lines = about, append(lines, line)
	}
	if len(lines) > 1 {
		d.change.Message = fmt.Sprintf("%s: %d items moved together\n\n%s", place, len(lines), strings.Join(lines, "\n"))
	}
	return nil
}

// moveTo takes to the other iteration also what the draft has of the item, which is named as it was.
func (d *draft) moveTo(item records.Item, iteration int) error {
	move, err := d.project.MoveItem(item, iteration)
	if err != nil {
		return err
	}
	d.change.Moves = append(d.change.Moves, move)
	for n, file := range d.change.Files {
		if inFolder(move.From)(file.Path) {
			d.change.Files[n].Path = move.To + strings.TrimPrefix(file.Path, move.From)
		}
	}
	for n, file := range d.change.Removed {
		if inFolder(move.From)(file) {
			d.change.Removed[n] = move.To + strings.TrimPrefix(file, move.From)
		}
	}
	from, _ := records.Place(move.From)
	d.says(move.To, "moved from "+from)
	return nil
}
