package core

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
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
		text, _, err = locateText(tx, project, labels)
		return err
	})
	return text, err
}

func locateText(tx *sql.Tx, project projectEntry, labels ItemLabels) (text Text, id int64, err error) {
	record, err := findTextRecord(tx, project.label, labels)
	if err != nil {
		return Text{}, 0, err
	}
	var place sql.NullString
	if err := tx.QueryRow(`SELECT document ->> '$.text.path' FROM records WHERE id = ?`, record.id).Scan(&place); err != nil {
		return Text{}, 0, err
	}
	record.place = place.String
	path, err := textPath(project, record)
	if err != nil {
		return Text{}, 0, err
	}
	return Text{Project: project.label, Type: record.recordType, Label: record.label, Path: path}, record.id, nil
}

type textRecord struct {
	id         int64
	recordType string
	iteration  string
	label      string
	place      string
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

// A record with no place has its text at the default one, so that a file written before places were
// recorded is served with no step of the person.
func textPath(project projectEntry, record textRecord) (string, error) {
	if record.place != "" {
		return filepath.Join(filepath.Dir(project.database), filepath.FromSlash(record.place)), nil
	}
	labels := []string{record.iteration, record.label}
	if record.recordType == iterationType {
		labels = labels[1:]
	}
	for _, label := range labels {
		if label == "." || label == ".." || strings.ContainsAny(label, "/\x00"+string(filepath.Separator)) {
			return "", fmt.Errorf("the label %q cannot be the name of a file, so no text can be kept for a record with it", label)
		}
	}
	labels[len(labels)-1] += ".md"
	return filepath.Join(append([]string{filepath.Dir(project.database), "iterations"}, labels...)...), nil
}
