package core

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Text struct {
	Project string `json:"project"`
	Type    string `json:"type"`
	Label   string `json:"label"`
	Path    string `json:"path"`
	Text    string `json:"text"`
	Version string `json:"version"`
}

const iterationType = "iteration"

// The type is that of the record whose text is read: an iteration, or else a story or a spike,
// whose label alone names it in the whole project.
func (w Workspace) ReadText(labels ItemLabels) (Text, error) {
	text, err := w.placeText(labels)
	if err != nil {
		return Text{}, err
	}
	content, err := os.ReadFile(text.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Text{}, err
	}
	text.Text, text.Version = string(content), versionOf(content)
	return text, nil
}

// The path is answered without reading the file, so that it is known even when the file cannot be read.
func (w Workspace) TextPath(labels ItemLabels) (string, error) {
	text, err := w.placeText(labels)
	return text.Path, err
}

func (w Workspace) placeText(labels ItemLabels) (Text, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Text{}, err
	}
	var text Text
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		text, _, _, err = w.locateText(tx, project, labels)
		return err
	})
	return text, err
}

func (w Workspace) locateText(tx *sql.Tx, project projectEntry, labels ItemLabels) (Text, TextPlace, int64, error) {
	record, err := findTextRecord(tx, project.label, labels)
	if err != nil {
		return Text{}, TextPlace{}, 0, err
	}
	place, _, err := placeOf(tx, project, record)
	if err != nil {
		return Text{}, TextPlace{}, 0, err
	}
	path, err := w.pathOf(project, record, place)
	if err != nil {
		return Text{}, TextPlace{}, 0, err
	}
	return Text{Project: project.label, Type: record.recordType, Label: record.label, Path: path}, place, record.id, nil
}

type textRecord struct {
	id         int64
	recordType string
	iteration  string
	label      string
}

func findTextRecord(tx *sql.Tx, project string, labels ItemLabels) (textRecord, error) {
	if labels.Type == iterationType {
		iteration, err := findIteration(tx, project, labels.Label)
		return textRecord{id: iteration.ID, recordType: iterationType, label: iteration.Label}, err
	}
	item, err := findItem(tx, project, labels.Label)
	if err != nil {
		return textRecord{}, err
	}
	return textRecord{id: item.ID, recordType: item.Type, iteration: item.Iteration, label: item.Label}, item.refuseOtherType(labels.Type)
}

// A record with no place has its text at the default one of the destination of the item texts, so
// that a file written before places were recorded is served with no step of the person.
func placeOf(tx *sql.Tx, project projectEntry, record textRecord) (place TextPlace, recorded bool, err error) {
	recordedPlace, err := recordedPlace(tx, record.id, record.recordType, record.label)
	if err != nil || recordedPlace != nil {
		return deref(recordedPlace), true, err
	}
	settings, _, err := readStorage(tx, project)
	if err != nil {
		return TextPlace{}, false, err
	}
	place, err = defaultPlace(settings.destination(itemTexts), record)
	return place, false, err
}

func deref(place *TextPlace) TextPlace {
	if place == nil {
		return TextPlace{}
	}
	return *place
}

func defaultPlace(texts Destination, record textRecord) (TextPlace, error) {
	labels := []string{record.iteration, record.label}
	if record.recordType == iterationType {
		labels = labels[1:]
	}
	for _, label := range labels {
		if err := refuseUnnamedFile(label); err != nil {
			return TextPlace{}, err
		}
	}
	labels[len(labels)-1] += ".md"
	return TextPlace{Storage: texts.Storage, Path: path.Join(append([]string{filepath.ToSlash(texts.Path)}, labels...)...)}, nil
}

type unnamedFile struct{ label string }

func (e unnamedFile) Error() string {
	return fmt.Sprintf("the label %q cannot be the name of a file, so no text can be kept for a record with it", e.label)
}

func refuseUnnamedFile(label string) error {
	if label == "." || label == ".." || strings.ContainsAny(label, "/\x00"+string(filepath.Separator)) {
		return unnamedFile{label: label}
	}
	return nil
}

func (w Workspace) pathOf(project projectEntry, record textRecord, place TextPlace) (string, error) {
	if place.Storage != storageRepository {
		return filepath.Join(filepath.Dir(project.database), filepath.FromSlash(place.Path)), nil
	}
	if w.root == "" {
		return "", fmt.Errorf("the text of %s %q is kept in the repository, at %s, and the server was not started inside "+
			"a checkout that can hold it, so it is neither read nor written", record.recordType, record.label, place.Path)
	}
	return filepath.Join(w.root, filepath.FromSlash(place.Path)), nil
}

// A text at the default place of a record with no place would be looked for at the new destination
// once item_texts changes, so the place it has is recorded first. A deleted record keeps its text too,
// for when it is recovered.
func (w Workspace) keepTextsWhereTheyAre(tx *sql.Tx, project projectEntry, texts Destination) error {
	records, err := recordsWithoutPlace(tx)
	if err != nil {
		return err
	}
	for _, record := range records {
		place, err := defaultPlace(texts, record)
		if errors.As(err, &unnamedFile{}) {
			continue
		}
		if err != nil {
			return err
		}
		path, err := w.pathOf(project, record, place)
		if err != nil {
			return err
		}
		_, err = os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := recordTextPlace(tx, record.id, place); err != nil {
			return err
		}
	}
	return nil
}

func recordsWithoutPlace(tx *sql.Tx) (records []textRecord, err error) {
	rows, err := tx.Query(`SELECT record.id, record.type, record.label, COALESCE(iteration.label, '')
		FROM records AS record LEFT JOIN records AS iteration ON iteration.id = record.parent AND record.type IN ` + itemTypes + `
		WHERE record.type IN ('iteration', 'story', 'spike') AND record.document -> '$.text_place' IS NULL`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var record textRecord
		if err := rows.Scan(&record.id, &record.recordType, &record.label, &record.iteration); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}
