package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func ValidateProjectLabel(label string) error {
	err := checkFolderName(label)
	if reason := records.WindowsRefuses(label); err == nil && reason != "" {
		err = errors.New(reason)
	}
	if err != nil {
		return fmt.Errorf("project label %q cannot be a folder name: %w", label, err)
	}
	return nil
}

func checkFolderName(name string) error {
	switch {
	case name == "":
		return errors.New("it is empty")
	case strings.ContainsAny(name, `/\`):
		return errors.New("it contains a path separator")
	case strings.HasPrefix(name, "."):
		return errors.New("it starts with a dot")
	case strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("it contains a control character")
	}
	return nil
}

// The command line reads these words as its verbs, its types and its operands, so a project labeled
// with one could not be told from them.
var reservedLabels = func() []string {
	words := slices.Concat(
		[]string{"mcp", "backlog", "list", "search", "show", "create", "edit", "move", "status", "close", "delete", "recover", "sync", "check", "setup", "use"},
		[]string{"project", "projects", "iteration", "iterations", "item", "items", "story", "stories", "spike", "spikes", "bug", "bugs", "criteria",
			"document", "documents", "text", "settings", "language", worktreesField, visibilityField, citationsField, "themes"},
		itemStatuses, []string{statusDeleted}, iterationStatuses, headingNames)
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
