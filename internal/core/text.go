package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Text{}, err
	}
	var record textRecord
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		record, err = findTextRecord(tx, project.label, labels)
		return err
	})
	if err != nil {
		return Text{}, err
	}
	text := Text{Project: project.label, Type: record.recordType, Label: record.label, Path: textPath(project, record)}
	content, err := os.ReadFile(text.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Text{}, err
	}
	sum := sha256.Sum256(content)
	text.Text, text.Version = string(content), hex.EncodeToString(sum[:8])
	return text, nil
}

type textRecord struct {
	recordType string
	iteration  string
	label      string
}

func findTextRecord(tx *sql.Tx, project string, labels ItemLabels) (textRecord, error) {
	if labels.Type == iterationType {
		iteration, err := findIteration(tx, project, labels.Label)
		return textRecord{recordType: iterationType, label: iteration.Label}, err
	}
	item, err := findItem(tx, project, labels.Label)
	if err != nil {
		return textRecord{}, err
	}
	return textRecord{recordType: item.Type, iteration: item.Iteration, label: item.Label}, item.refuseOtherType(labels.Type)
}

// The place of a text is decided here alone, so that it can later come from the record or from the
// settings of the project without touching the reads and writes.
func textPath(project projectEntry, record textRecord) string {
	texts := filepath.Join(filepath.Dir(project.database), "iterations")
	if record.recordType == iterationType {
		return filepath.Join(texts, record.label+".md")
	}
	return filepath.Join(texts, record.iteration, record.label+".md")
}
