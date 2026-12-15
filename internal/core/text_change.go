package core

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type TextChange struct {
	Project string
	Label   string
	Type    string
	Text    string
	Version string
}

// The file is written inside the write transaction of the database, so that agents writing the
// same text take turns; a person saving in an editor does not take part in that turn.
func (w Workspace) ChangeText(change TextChange) (Text, error) {
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Text{}, err
	}
	var text Text
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		text, err = locateText(tx, project, ItemLabels{Project: change.Project, Label: change.Label, Type: change.Type})
		if err != nil {
			return err
		}
		return replaceText(text.Path, []byte(change.Text))
	})
	if err != nil {
		return Text{}, err
	}
	text.Text, text.Version = change.Text, versionOf([]byte(change.Text))
	return text, nil
}

// The new text is put in place only where no file is, so that a file saved by an editor after the
// current one was moved aside is never overwritten.
func replaceText(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	written, err := writeBeside(path, content)
	if err != nil {
		return err
	}
	err = os.Rename(path, path+".previous")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, os.Remove(written))
	}
	if err := renameNoReplace(written, path); err != nil {
		return errors.Join(err, os.Remove(written))
	}
	return nil
}

func writeBeside(path string, content []byte) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	if _, err := file.Write(content); err != nil {
		return "", errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	if err := file.Close(); err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}
	return file.Name(), nil
}
