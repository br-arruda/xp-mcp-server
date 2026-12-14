package core

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

func ValidateProjectLabel(label string) error {
	if err := checkFolderName(label); err != nil {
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
