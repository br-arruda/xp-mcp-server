package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
)

type ItemChange struct {
	Project  string
	Label    string
	Version  string
	Title    string
	Document map[string]any
}

func (w Workspace) ChangeItem(change ItemChange) (Item, error) {
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Item{}, err
	}
	labels := ItemLabels{Project: change.Project, Label: change.Label}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels)
		if err != nil {
			return err
		}
		if err := item.refuseIfClosed(); err != nil {
			return err
		}
		if change.Version != item.Version {
			return staleVersion(item, change.Version)
		}
		if change.Title != "" {
			item.Title = change.Title
		}
		maps.Copy(item.Document, change.Document)
		if err := validateDocument[item.Type](item.Document); err != nil {
			return err
		}
		document, err := json.Marshal(item.stored())
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE records SET title = ?, updated_at = `+now+`, document = ? WHERE id = ?`,
			item.Title, string(document), item.ID)
		if err != nil {
			return err
		}
		item, err = findItem(tx, project.label, labels)
		return err
	})
	return item, err
}

func (item Item) stored() map[string]any {
	document := maps.Clone(item.Document)
	if item.StartedAt != "" {
		document["started_at"] = item.StartedAt
	}
	if item.StartedBy != "" {
		document["started_by"] = item.StartedBy
	}
	return document
}

// The current item goes whole into the refusal so that the caller merges its change into it and
// tries again without another read.
func staleVersion(current Item, read string) error {
	content, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return fmt.Errorf("%s %q changed since version %s was read, and nothing was changed; merge your change "+
		"into the %s as it is now, below, and try again with its version:\n%s",
		current.Type, current.Label, read, current.Type, content)
}
