package core

import (
	"fmt"
	"path"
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
		if held.Status != statusPending {
			return fmt.Errorf("%s; only a pending %s changes iteration, because the work "+
				"started on it belongs to the iteration it was started in", strings.TrimSpace(fmt.Sprintf("%s %d is in progress %s", held.Type, held.Number, whoHas(held))), held.Type)
		}
		if number == held.Iteration {
			return fmt.Errorf("%s %d is already in iteration %d", held.Type, held.Number, number)
		}
		target, err := findOpenIteration(d.project, number, onlyToAnOpenIteration)
		if err != nil {
			return err
		}
		if err := w.refuseStale(d, held, move.Version); err != nil {
			return err
		}
		if err := d.edit(held.Path, records.SetField("updated_at", now())); err != nil {
			return err
		}
		from, _ := records.Place(held.Path)
		d.says(path.Join(path.Dir(target.Path), records.RecordOf(held.Path)), "moved from "+from)
		return d.moveTo(held, number)
	})
}

func (d *draft) moveTo(item records.Item, iteration int) error {
	move, err := d.project.MoveItem(item, iteration)
	if err != nil {
		return err
	}
	d.change.Moves = append(d.change.Moves, move)
	for n, file := range d.change.Files {
		if file.Path == item.Path && item.Path == move.From {
			d.change.Files[n].Path = move.To
		} else if file.Path == item.Path {
			d.change.Files[n].Path = path.Join(move.To, path.Base(file.Path))
		}
	}
	return nil
}
