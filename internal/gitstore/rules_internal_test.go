package gitstore

import (
	"strings"
	"testing"
)

// A checkout on Windows may give every file CRLF, and what xp writes at the root of the records goes to every host.
func TestNoFileOfTheRecordsThatTheBinaryCarriesHasCRLF(t *testing.T) {
	for name, carried := range map[string]string{
		"records.gitignore": defaultRules, "records.pre-commit-config.yaml": defaultHooks, "records.markdownlint.yaml": defaultMarkdown,
		"records.pre-commit-config.0.11.0.yaml": hooksOf0110, "records.pre-commit-config.0.13.0.yaml": hooksOf0130,
	} {
		if strings.Contains(carried, "\r\n") {
			t.Errorf("the carried file %s has CRLF, want LF alone, as .gitattributes asks of every checkout", name)
		}
	}
}
