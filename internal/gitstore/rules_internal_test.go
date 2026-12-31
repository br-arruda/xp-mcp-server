package gitstore

import (
	"regexp"
	"strings"
	"testing"
)

// A checkout on Windows may give every file CRLF, and what xp writes at the root of the records goes to every host.
func TestNoFileOfTheRecordsThatTheBinaryCarriesHasCRLF(t *testing.T) {
	for name, carried := range map[string]string{
		"records.gitignore": defaultRules, "records.pre-commit-config.yaml": defaultHooks, "records.markdownlint.yaml": defaultMarkdown,
		"records.pre-commit-config.0.11.0.yaml": hooksOf0110, "records.pre-commit-config.0.13.0.yaml": hooksOf0130,
		"records.pre-commit-config.0.22.0.yaml": hooksOf0220, "records.pre-commit-config.0.25.0.yaml": hooksOf0250,
	} {
		if strings.Contains(carried, "\r\n") {
			t.Errorf("the carried file %s has CRLF, want LF alone, as .gitattributes asks of every checkout", name)
		}
	}
}

func TestWhatRewritesFilesLeavesTheCodeOfASpikeAlone(t *testing.T) {
	_, rest, _ := strings.Cut(defaultHooks, "exclude: &code-of-a-spike ")
	pattern, _, _ := strings.Cut(rest, "\n")
	// The regular expressions of Go have no lookahead.
	folder, hasReport := strings.CutSuffix(pattern, `(?!README\.md$)`)
	if !hasReport {
		t.Fatalf("the pattern is %q, want it to leave the report of the spike in", pattern)
	}
	isCode := regexp.MustCompile(folder)
	for file, want := range map[string]bool{
		"acme/sample/website/spikes/K002/notes.md": true, "acme/projects/website/spikes/K002/docs/notes.md": true,
		"acme/sample/website/stories/S001.md": false, "acme/sample/website/bugs/B001.md": false, "acme/sample/website/iterations/01.md": false,
	} {
		if isCode.MatchString(file) != want {
			t.Errorf("%s is taken for code of a spike: %t, want %t", file, !want, want)
		}
	}
}
