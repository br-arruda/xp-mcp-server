package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// The command line reads these words as its verbs, its types and its operands, so a record labeled
// with one could not be told from them.
var reservedLabels = func() []string {
	words := slices.Concat(
		[]string{"mcp", "backlog", "list", "show", "create", "edit", "move", "status", "close", "delete", "recover", "install"},
		[]string{"project", "projects", "iteration", "iterations", "item", "items", "story", "stories", "spike", "spikes",
			"text", "settings", "language", "skill"},
		itemStatuses, []string{statusDeleted}, iterationStatuses)
	for _, destination := range defaultStorage {
		if !slices.Contains(words, destination.Artifact) {
			words = append(words, destination.Artifact)
		}
	}
	return words
}()

func ReservedLabels() []string {
	return slices.Clone(reservedLabels)
}

func refuseReservedLabel(recordType, label string) error {
	if slices.Contains(reservedLabels, label) {
		return fmt.Errorf("the %s label %q is a word of the command line; a label cannot be any of: %s",
			recordType, label, strings.Join(reservedLabels, ", "))
	}
	return nil
}

func checkLabelAndTitle(recordType, label, title string) error {
	for _, field := range []struct{ name, value string }{{"label", label}, {"title", title}} {
		if field.value == "" {
			return fmt.Errorf("the %s field %q is empty", recordType, field.name)
		}
	}
	return refuseReservedLabel(recordType, label)
}

func labelTaken(tx *sql.Tx, recordType string, parent int64, label string) (bool, error) {
	var taken bool
	err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM records WHERE type = ? AND parent = ? AND label = ?)`,
		recordType, parent, label).Scan(&taken)
	return taken, err
}
