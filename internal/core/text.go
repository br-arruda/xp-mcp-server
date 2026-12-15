package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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

func (w Workspace) ReadText(labels ItemLabels) (Text, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Text{}, err
	}
	var item Item
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels.Label)
		return err
	})
	if err != nil {
		return Text{}, err
	}
	text := Text{Project: project.label, Type: item.Type, Label: item.Label}
	text.Path = textPath(project, item.Iteration, item.Label)
	content, err := os.ReadFile(text.Path)
	if err != nil {
		return Text{}, err
	}
	sum := sha256.Sum256(content)
	text.Text, text.Version = string(content), hex.EncodeToString(sum[:8])
	return text, nil
}

func textPath(project projectEntry, iteration, label string) string {
	return filepath.Join(filepath.Dir(project.database), "iterations", iteration, label+".md")
}
