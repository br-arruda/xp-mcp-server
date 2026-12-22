package gitstore

import (
	"strings"
	"testing"
)

// A checkout on Windows may give every file CRLF, and what xp writes at the root of the records goes to every host.
func TestNoFileOfTheRecordsThatTheBinaryCarriesHasCRLF(t *testing.T) {
	for name, carried := range map[string]string{
		"records.gitignore": defaultRules, "records.pre-commit-config.yaml": defaultHooks, "records.markdownlint.yaml": defaultMarkdown,
	} {
		if strings.Contains(carried, "\r\n") {
			t.Errorf("the carried file %s has CRLF, want LF alone, as .gitattributes asks of every checkout", name)
		}
	}
}
