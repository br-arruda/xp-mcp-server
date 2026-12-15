package core

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// A label that cannot name a file has no text, so an item with one moves with nothing to take along.
// A recorded place follows the item even without its file, so that the next write is not under the
// old iteration. The text stays in its storage, moving to the folder of the new iteration beside the
// one it is in.
func (w Workspace) moveText(tx *sql.Tx, project projectEntry, item Item, iteration string) error {
	record := textRecord{id: item.ID, recordType: item.Type, iteration: item.Iteration, label: item.Label}
	place, recorded, err := placeOf(tx, project, record)
	if errors.As(err, &unnamedFile{}) {
		return nil
	}
	if err != nil {
		return err
	}
	from, err := w.pathOf(project, record, place)
	if err != nil {
		return err
	}
	_, err = os.Lstat(from)
	missing := errors.Is(err, fs.ErrNotExist)
	if missing && !recorded {
		return nil
	}
	if err != nil && !missing {
		return err
	}
	if err := refuseUnnamedFile(iteration); err != nil {
		return err
	}
	place.Path = path.Join(path.Dir(path.Dir(place.Path)), iteration, path.Base(place.Path))
	if missing {
		return recordTextPlace(tx, item.ID, place)
	}
	to, err := w.pathOf(project, record, place)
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
	return recordTextPlace(tx, item.ID, place)
}

func moveTextFile(item Item, iteration, from, to string) error {
	err := renameNoReplace(from, to)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the text of %s %q cannot go to iteration %q, because %s already exists; nothing was moved",
			item.Type, item.Label, iteration, to)
	}
	return err
}
