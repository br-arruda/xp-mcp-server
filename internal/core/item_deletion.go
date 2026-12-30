package core

import (
	"cmp"
	"fmt"
	"io/fs"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func (w Workspace) DeleteItem(name ItemName) (Item, error) {
	return w.writeItem(name, named{}, findItemEvenDeleted, func(d *draft, held records.Item) error {
		if held.Status == statusDeleted {
			return fmt.Errorf("%s %d is already deleted since %s", held.Type, held.Number, LocalTime(held.DeletedAt))
		}
		return d.delete(held)
	})
}

func (d *draft) delete(held records.Item) error {
	d.says(held.Path, "deleted")
	return d.edit(held.Path, records.SetField("status", statusDeleted),
		records.SetField("status_before_deletion", held.Status), records.SetField("deleted_at", now()))
}

type ItemRecovery struct {
	Project string
	Number  string
	Type    string
	Status  string
}

func (w Workspace) RecoverItem(recovery ItemRecovery) (Item, error) {
	name := ItemName{Project: recovery.Project, Number: recovery.Number, Type: recovery.Type}
	return w.writeItem(name, named{}, findItemEvenDeleted, func(d *draft, held records.Item) error {
		if err := checkRecovery(d.project, held, recovery.Status); err != nil {
			return err
		}
		d.says(held.Path, "recovered")
		return d.edit(held.Path, records.SetField("status", recovery.Status),
			records.RemoveField("status_before_deletion"), records.RemoveField("deleted_at"))
	})
}

func checkRecovery(project records.Project, item records.Item, status string) error {
	if err := refuseUnlessDeleted(item); err != nil {
		return err
	}
	if status != item.StatusBeforeDeletion {
		return fmt.Errorf(`%s %d was %s when it was deleted, and it comes back only as %s; `+
			`"xp status" changes its status after the recovery, under the usual rules`,
			item.Type, item.Number, item.StatusBeforeDeletion, item.StatusBeforeDeletion)
	}
	if item.IsUnplanned() {
		return nil
	}
	switch status {
	case statusDiscarded:
		iteration, err := findIteration(project, item.Iteration)
		if err == nil && iteration.Ending == endingFinished {
			err = fmt.Errorf("iteration %d closed as finished on %s; a discarded item would contradict it", iteration.Number, LocalTime(iteration.ClosedAt))
		}
		return err
	case statusPending, statusInProgress:
		_, err := findOpenIteration(project, item.Iteration, "a closed iteration never holds an open item")
		return err
	}
	return nil
}

type DeletedItems struct {
	Project string        `json:"project"`
	Items   []DeletedItem `json:"items"`
}

type DeletedItem struct {
	// Only where the items of several projects are together.
	Project              string `json:"-"`
	Type                 string `json:"type"`
	Number               int    `json:"number"`
	Iteration            int    `json:"iteration,omitempty"`
	Title                string `json:"title"`
	StatusBeforeDeletion string `json:"status_before_deletion"`
	DeletedAt            string `json:"deleted_at"`
}

func (w Workspace) ReadDeletedItems(project, itemType string) (DeletedItems, error) {
	deleted := DeletedItems{Items: []DeletedItem{}}
	err := w.read(project, func(project records.Project, _ fs.FS) error {
		deleted.Project = project.Label
		for _, item := range allItems(project) {
			if item.Status == statusDeleted && (itemType == "" || item.Type == itemType) {
				deleted.Items = append(deleted.Items, DeletedItem{
					Type: item.Type, Number: item.Number, Iteration: item.Iteration, Title: item.Title,
					StatusBeforeDeletion: item.StatusBeforeDeletion, DeletedAt: item.DeletedAt,
				})
			}
		}
		slices.SortStableFunc(deleted.Items, func(a, b DeletedItem) int {
			return cmp.Or(cmp.Compare(a.DeletedAt, b.DeletedAt), cmp.Compare(a.Number, b.Number))
		})
		return nil
	})
	return deleted, err
}

func (w Workspace) ReadDeletedItem(name ItemName) (item Item, err error) {
	err = w.read(name.Project, func(project records.Project, _ fs.FS) error {
		held, err := findItemEvenDeleted(project, name)
		if err != nil {
			return err
		}
		if err := refuseUnlessDeleted(held); err != nil {
			return err
		}
		item, err = w.answerItem(project, held)
		return err
	})
	return item, err
}

func refuseUnlessDeleted(item records.Item) error {
	if item.Status != statusDeleted {
		return fmt.Errorf("%s %d is not deleted", item.Type, item.Number)
	}
	return nil
}
