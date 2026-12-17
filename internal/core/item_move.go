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

// MoveItem takes a pending item to another iteration.
func (w Workspace) MoveItem(move ItemMove) (Item, error) {
	name := ItemName{Project: move.Project, Number: move.Number}
	return w.writeItem(name, named{iterations: []string{move.Iteration}}, findItem, func(d *draft, held records.Item) error {
		if err := refuseIfClosed(held); err != nil {
			return err
		}
		if move.Iteration == "" {
			return ArgumentError{Before: "moving a " + held.Type + " needs ", Argument: "iteration"}
		}
		number, err := parseIterationNumber(move.Iteration)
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
		return d.moveTo(held, number)
	})
}

func refuseMove(project records.Project, held records.Item, iteration int) error {
	if held.Status != statusPending {
		return fmt.Errorf("%s; only a pending %s changes iteration, because the work "+
			"started on it belongs to the iteration it was started in", strings.TrimSpace(fmt.Sprintf("%s %d is in progress %s", held.Type, held.Number, whoHas(held))), held.Type)
	}
	if iteration == held.Iteration {
		return fmt.Errorf("%s %d is already in iteration %d", held.Type, held.Number, iteration)
	}
	_, err := findOpenIteration(project, iteration, onlyToAnOpenIteration)
	return err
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
