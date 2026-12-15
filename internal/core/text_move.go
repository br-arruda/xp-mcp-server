package core

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// A label that cannot name a file has no text, so an item with one moves with nothing to take along.
func moveText(tx *sql.Tx, project projectEntry, item Item, iteration string) error {
	record := textRecord{recordType: item.Type, iteration: item.Iteration, label: item.Label}
	if item.Text != nil {
		record.place = item.Text.Path
	}
	from, err := textPath(project, record)
	if err != nil {
		return nil
	}
	if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	record.iteration, record.place = iteration, ""
	to, err := textPath(project, record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	if err := moveTextFile(item, iteration, from, to); err != nil {
		return err
	}
	if err := moveTextFile(item, iteration, from+".previous", to+".previous"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, os.Rename(to, from))
	}
	return recordTextPlace(tx, project, item.ID, to)
}

func moveTextFile(item Item, iteration, from, to string) error {
	err := renameNoReplace(from, to)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the text of %s %q cannot go to iteration %q, because %s already exists; nothing was moved",
			item.Type, item.Label, iteration, to)
	}
	return err
}
