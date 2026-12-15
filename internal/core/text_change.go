package core

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf8"
)

type TextChange struct {
	Project string
	Label   string
	Type    string
	Text    string
	Version string
	Append  bool
	// The tools set it: a text that is not UTF-8 reaches them damaged, so they neither write it nor
	// answer it, while the command line writes bytes.
	OnlyUTF8 bool
}

// The file is written inside the write transaction of the database, so that agents writing the
// same text take turns; a person saving in an editor does not take part in that turn.
func (w Workspace) ChangeText(change TextChange) (Text, error) {
	if change.Append && change.Version != "" {
		return Text{}, errors.New("give either the version of the text that was read, to replace it, or append, to add to its end, not both")
	}
	if !change.Append && change.Version == "" {
		return Text{}, errors.New("give the version of the text that was read, to replace it, or append, to add to its end")
	}
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Text{}, err
	}
	var text Text
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		var id int64
		text, id, err = locateText(tx, project, ItemLabels{Project: change.Project, Label: change.Label, Type: change.Type})
		if err != nil {
			return err
		}
		if err := recordTextPlace(tx, project, id, text.Path); err != nil {
			return err
		}
		content := []byte(change.Text)
		if change.Append {
			if current, err := os.ReadFile(text.Path); err == nil && change.OnlyUTF8 && !utf8.Valid(current) {
				return text.RefuseUnlessUTF8(current)
			}
			content, err = appendText(text.Path, content)
			text.Text, text.Version = string(content), versionOf(content)
			return err
		}
		text.Text, text.Version = change.Text, versionOf(content)
		return replaceText(text, content, change.Version, change.OnlyUTF8)
	})
	var stale StaleText
	if change.OnlyUTF8 && errors.As(err, &stale) {
		err = cmp.Or(stale.Current.RefuseUnlessUTF8([]byte(stale.Current.Text)), err)
	}
	if err == nil && change.OnlyUTF8 {
		err = text.RefuseUnlessUTF8([]byte(text.Text))
	}
	if err != nil {
		return Text{}, err
	}
	return text, nil
}

// RefuseUnlessUTF8 refuses a content that is not UTF-8 in words that never carry it.
func (t Text) RefuseUnlessUTF8(content []byte) error {
	if utf8.Valid(content) {
		return nil
	}
	return fmt.Errorf("the text of %s %q is in a file that is not UTF-8 text, so it cannot be answered here without damage; "+
		`a person reads it at the command line, with "xp show text %s %s"`, t.Type, t.Label, t.Type, t.Label)
}

type TextPlace struct {
	Storage string `json:"storage"`
	Path    string `json:"path"`
}

// A place is used only when it is one the server writes, so that a document changed by other means
// never sends a read or a write outside the folder of the project.
func parsePlace(recorded sql.NullString) (*TextPlace, error) {
	if !recorded.Valid {
		return nil, nil
	}
	var place TextPlace
	if err := json.Unmarshal([]byte(recorded.String), &place); err != nil {
		return nil, err
	}
	if place.Storage != "local" || !filepath.IsLocal(filepath.FromSlash(place.Path)) {
		return nil, errors.New("its storage is not local or its path is not inside the folder of the project")
	}
	return &place, nil
}

// A place that cannot be used is left out of what is answered, so that it breaks no read of the
// record and no list; reading or writing the text says what is wrong.
func answeredPlace(recorded sql.NullString) *TextPlace {
	place, err := parsePlace(recorded)
	if err != nil {
		return nil
	}
	return place
}

func recordedPlace(tx *sql.Tx, id int64, recordType, label string) (string, error) {
	var recorded sql.NullString
	if err := tx.QueryRow(`SELECT document -> '$.text_place' FROM records WHERE id = ?`, id).Scan(&recorded); err != nil {
		return "", err
	}
	place, err := parsePlace(recorded)
	if err != nil {
		return "", fmt.Errorf("the place recorded for the text of %s %q is not one the server writes, so its text is neither "+
			"read nor written: %s: %w", recordType, label, recorded.String, err)
	}
	if place == nil {
		return "", nil
	}
	return place.Path, nil
}

// The storage is recorded although local is the only one, because nothing migrates a database later.
// The path is relative to the folder of the project, so that a copied folder still finds its texts.
func recordTextPlace(tx *sql.Tx, project projectEntry, id int64, path string) error {
	relative, err := filepath.Rel(filepath.Dir(project.database), path)
	if err != nil {
		return err
	}
	place, err := json.Marshal(TextPlace{Storage: "local", Path: filepath.ToSlash(relative)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE records SET document = json_set(document, '$.text_place', json(?)) WHERE id = ?`, string(place), id)
	return err
}

// The whole text is answered from the file, because it may hold more than the caller last read.
func appendText(path string, content []byte) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := file.Write(content); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// The new text is put in place only where no file is, so that a file saved by an editor after the
// current one was moved aside is never overwritten. What was moved is compared rather than the file
// in place, because a save can land between comparing a file and replacing it. It is moved under a
// name of its own, so that a refused write leaves the previous copy as it was.
func replaceText(text Text, content []byte, version string, onlyUTF8 bool) error {
	_, err := os.Stat(filepath.Dir(text.Path))
	if errors.Is(err, fs.ErrNotExist) && version != versionOf(nil) {
		return staleText(text, nil, version)
	}
	if err := os.MkdirAll(filepath.Dir(text.Path), 0o700); err != nil {
		return err
	}
	written, err := writeBeside(text.Path, content)
	if err != nil {
		return err
	}
	if err := placeText(text, written, version, onlyUTF8); err != nil {
		return errors.Join(err, os.Remove(written))
	}
	return nil
}

func placeText(text Text, written, version string, onlyUTF8 bool) error {
	aside, moved, err := moveAside(text, version)
	if err != nil {
		return err
	}
	textMovedAside()
	if versionOf(moved) != version || (onlyUTF8 && !utf8.Valid(moved)) {
		return putBack(text, aside, version, staleText(text, moved, version))
	}
	err = renameNoReplace(written, text.Path)
	if errors.Is(err, fs.ErrExist) {
		return tookThePlace(text, aside, version)
	}
	if err != nil {
		return putBack(text, aside, version, notWritten(text.Path, err))
	}
	return keepAsPrevious(aside, text.Path)
}

func notWritten(path string, err error) error {
	return fmt.Errorf("the text at %s was not written, and it is back in its place: %w", path, err)
}

func putBack(text Text, aside, version string, refusal error) error {
	if aside == "" {
		return refusal
	}
	err := renameNoReplace(aside, text.Path)
	if errors.Is(err, fs.ErrExist) {
		return tookThePlace(text, aside, version)
	}
	if err != nil {
		return fmt.Errorf("the text at %s was not written, and it is left in %s, because it could not go back: %w", text.Path, aside, err)
	}
	return refusal
}

// What was moved aside is exactly what the file that took its place replaced, so it is the previous
// copy whether the write would have been refused or not.
func tookThePlace(text Text, aside, version string) error {
	saved, err := os.ReadFile(text.Path)
	if err != nil {
		return errors.Join(err, keepAsPrevious(aside, text.Path))
	}
	refusal := staleText(text, saved, version)
	if aside == "" {
		return refusal
	}
	if err := keepAsPrevious(aside, text.Path); err != nil {
		return errors.Join(refusal, err)
	}
	refusal.Replaced = text.Path + ".previous"
	return refusal
}

func keepAsPrevious(aside, path string) error {
	if aside == "" {
		return nil
	}
	return os.Rename(aside, path+".previous")
}

// The tests set it to save a file in place of the text at the one moment no other event reaches.
var textMovedAside = func() {}

// A text that has no file is moved aside as the empty text, and its name aside is empty. A text that
// cannot be read once aside goes back to its place.
func moveAside(text Text, version string) (aside string, moved []byte, err error) {
	file, err := os.CreateTemp(filepath.Dir(text.Path), "."+filepath.Base(text.Path)+".aside.*")
	if err != nil {
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		return "", nil, errors.Join(err, os.Remove(file.Name()))
	}
	err = os.Rename(text.Path, file.Name())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, os.Remove(file.Name())
	}
	if err != nil {
		return "", nil, errors.Join(err, os.Remove(file.Name()))
	}
	moved, err = os.ReadFile(file.Name())
	if err != nil {
		return "", nil, putBack(text, file.Name(), version, notWritten(text.Path, err))
	}
	return file.Name(), moved, nil
}

// The current text goes whole into the refusal so that the caller merges its text into it and tries
// again without another read.
func staleText(current Text, content []byte, read string) StaleText {
	current.Text, current.Version = string(content), versionOf(content)
	return StaleText{Current: current, Read: read}
}

// StaleText keeps its parts apart so that the command line tells a person where the text is rather
// than answering it as JSON, as the refusal does for an assistant.
type StaleText struct {
	Current Text
	Read    string
	// The path of the previous copy, when another file took the place of the text being written.
	Replaced string
}

func (e StaleText) Changed() string {
	return fmt.Sprintf("the text of %s %q changed since version %s was read, and nothing was written",
		e.Current.Type, e.Current.Label, e.Read)
}

func (e StaleText) TookThePlace() string {
	if e.Replaced == "" {
		return ""
	}
	return fmt.Sprintf("another file took the place of %s while the text was being written, and the text it replaced is kept in %s",
		e.Current.Path, e.Replaced)
}

func (e StaleText) Error() string {
	answer, err := json.Marshal(e.Current)
	if err != nil {
		return err.Error()
	}
	refusal := e.Changed() + "; merge your text into the text as it is now, below, and try again with its version:\n" + string(answer)
	if took := e.TookThePlace(); took != "" {
		return took + "; " + refusal
	}
	return refusal
}

// The new file takes the mode of the one it replaces, so that a write never changes who may read the text.
func writeBeside(path string, content []byte) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return "", err
	}
	if replaced, err := os.Stat(path); err == nil {
		if err := file.Chmod(replaced.Mode().Perm()); err != nil {
			return "", errors.Join(err, file.Close(), os.Remove(file.Name()))
		}
	}
	if _, err := file.Write(content); err != nil {
		return "", errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	if err := file.Close(); err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}
	return file.Name(), nil
}
