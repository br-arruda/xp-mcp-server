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
// A recorded place follows the item even without its file, so that the next write is not under the
// old iteration.
func moveText(tx *sql.Tx, project projectEntry, item Item, iteration string) error {
	place, err := recordedPlace(tx, item.ID, item.Type, item.Label)
	if err != nil {
		return err
	}
	record := textRecord{recordType: item.Type, iteration: item.Iteration, label: item.Label, place: place}
	from, err := textPath(project, record)
	if err != nil {
		return nil
	}
	_, err = os.Lstat(from)
	missing := errors.Is(err, fs.ErrNotExist)
	if missing && place == "" {
		return nil
	}
	if err != nil && !missing {
		return err
	}
	record.iteration, record.place = iteration, ""
	to, err := textPath(project, record)
	if err != nil {
		return err
	}
	if missing {
		return recordTextPlace(tx, project, item.ID, to)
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
