package core

import (
	"fmt"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type ItemMove struct {
	Project   string
	Number    string
	Version   string
	Iteration string
}

// MoveItem takes a pending item to another iteration, or to the backlog.
func (w Workspace) MoveItem(move ItemMove) (Item, error) {
	name := ItemName{Project: move.Project, Number: move.Number}
	return w.writeItem(name, named{iterations: []string{move.Iteration}}, findItem, func(d *draft, held records.Item) error {
		if err := refuseIfClosed(held); err != nil {
			return err
		}
		if move.Iteration == "" {
			return ArgumentError{Before: "moving a " + held.Type + " needs ", Argument: "iteration"}
		}
		number, err := parsePlace(move.Iteration)
		if err != nil {
			return err
		}
		if err := refuseMove(d.project, held, number); err != nil {
			return err
		}
		if err := w.refuseStale(d, held, move.Version); err != nil {
			return err
		}
		if err := d.edit(held.Path, records.SetField("updated_at", now())); err != nil {
			return err
		}
		if err := refuseUnready(held, number); err != nil {
			return err
		}
		return d.moveTo(held, number)
	})
}

func refuseMove(project records.Project, held records.Item, iteration int) error {
	// What a person or a join left in progress in the backlog has no other way out of it.
	if held.Status != statusPending && !held.IsUnplanned() {
		return fmt.Errorf("%s; only a pending %s changes iteration, because the work "+
			"started on it belongs to the iteration it was started in", strings.TrimSpace(fmt.Sprintf("%s %d is in progress %s", held.Type, held.Number, whoHas(held))), held.Type)
	}
	if iteration == held.Iteration {
		return fmt.Errorf("%s %d is already in %s", held.Type, held.Number, records.PlaceInWords(iteration))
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
