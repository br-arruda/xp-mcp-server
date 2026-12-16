package core_test

import (
	"testing"

	core "github.com/br-arruda/xp-mcp-server/internal/newcore"
)

func TestAProjectLabelThatCanBeAFolderNameIsAccepted(t *testing.T) {
	for _, label := range []string{"feature-a", "project 01", "migração", "Ação_2"} {
		if err := core.ValidateProjectLabel(label); err != nil {
			t.Errorf("ValidateProjectLabel(%q) = %v, want nil", label, err)
		}
	}
}

func TestAProjectLabelThatCannotBeAFolderNameIsRefused(t *testing.T) {
	for _, label := range []string{
		"",
		"a/b",
		`a\b`,
		".",
		"..",
		".hidden",
		"tab\there",
		"null\x00byte",
		"line\nbreak",
		"delete\x7f",
	} {
		if err := core.ValidateProjectLabel(label); err == nil {
			t.Errorf("ValidateProjectLabel(%q) = nil, want an error", label)
		}
	}
}
