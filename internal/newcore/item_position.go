package core

import (
	"fmt"
	"path"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type ItemMove struct {
	Project   string
	Number    string
	Version   string
	Before    string
	Iteration string
}

func (w Workspace) ChangeItemPosition(move ItemMove) (Item, error) {
	name := ItemName{Project: move.Project, Number: move.Number}
	return w.writeItem(name, findItem, func(d *draft, held records.Item) error {
		if err := refuseIfClosed(held); err != nil {
			return err
		}
		number, err := targetOf(held, move)
		if err != nil {
			return err
		}
		target, err := findOpenIteration(d.project, number, onlyToAnOpenIteration)
		if err != nil {
			return err
		}
		order, at, err := orderWith(held, target, move.Before)
		if err != nil {
			return err
		}
		if err := w.refuseStale(d, held, move.Version); err != nil {
			return err
		}
		where := "moved to the end"
		if at+1 < len(order) {
			_, next := records.Place(order[at+1].Path)
			where = "moved before " + next
		}
		d.says(held.Path, where)
		if err := d.placeInOrder(order, at); err != nil {
			return err
		}
		if number == held.Iteration {
			return nil
		}
		from, _ := records.Place(held.Path)
		d.says(path.Join(path.Dir(target.Path), records.RecordOf(held.Path)), "moved from "+from)
		return d.moveTo(held, number)
	})
}

func targetOf(item records.Item, move ItemMove) (int, error) {
	if move.Iteration == "" {
		return item.Iteration, nil
	}
	target, err := parseIterationNumber(move.Iteration)
	if err != nil || target == item.Iteration {
		return target, err
	}
	if item.Status != statusPending {
		return 0, fmt.Errorf("%s %d is %s since %s; only a pending %s changes iteration, because the work "+
			"started on it belongs to the iteration it was started in", item.Type, item.Number, item.Status, since(item), item.Type)
	}
	return target, nil
}

func orderWith(item records.Item, target records.Iteration, before string) (order []records.Item, at int, err error) {
	order = slices.DeleteFunc(slices.Clone(target.Items), func(other records.Item) bool { return other.Number == item.Number })
	if before == "" {
		return append(order, item), len(order), nil
	}
	number, _, err := parseItemNumber(before)
	if err != nil {
		return nil, 0, err
	}
	if number == item.Number {
		return nil, 0, fmt.Errorf("%s %d cannot go before itself", item.Type, item.Number)
	}
	at = slices.IndexFunc(order, func(other records.Item) bool { return other.Number == number })
	if at < 0 {
		return nil, 0, fmt.Errorf("story or spike %d is not in iteration %d", number, target.Number)
	}
	if order[at].Status == statusDeleted {
		return nil, 0, deletedNumber(number)
	}
	return slices.Insert(order, at, item), at, nil
}

// Only the items whose position has to grow for the new order are written; one without a position
// already comes after the others, and gets one only when the item placed goes after it.
func (d *draft) placeInOrder(order []records.Item, placed int) error {
	last := 0
	for n, item := range order {
		if n != placed && (item.Position > last || item.Position == 0 && n > placed) {
			last = max(last, item.Position)
			continue
		}
		last++
		edits := []records.Edit{records.SetField("position", last)}
		if n == placed {
			edits = append(edits, records.SetField("updated_at", now()))
		}
		if err := d.edit(item.Path, edits...); err != nil {
			return err
		}
	}
	return nil
}

func (d *draft) moveTo(item records.Item, iteration int) error {
	move, err := d.project.MoveItem(item, iteration)
	if err != nil {
		return err
	}
	d.change.Move = &move
	for n, file := range d.change.Files {
		if file.Path == item.Path && item.Path == move.From {
			d.change.Files[n].Path = move.To
		} else if file.Path == item.Path {
			d.change.Files[n].Path = path.Join(move.To, path.Base(file.Path))
		}
	}
	return nil
}
