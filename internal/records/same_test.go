package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestACorrectionReadsTheSameWhileTheFieldsAndTheSectionsStay(t *testing.T) {
	project := records.Project{Settings: records.Settings{Sections: map[string]string{"acceptance_criteria": "Acceptance criteria"}}}
	const text = "---\nstatus: pending\n---\n# \"a \"\n## Acceptance criteria:\n\n## Acceptance criteria\n* one  \n##two\n\n## Notes:\n"
	for name, test := range map[string]struct {
		old, corrected string
		want           bool
	}{
		"the marks of a list":               {"* one  ", "- one", true},
		"the heading of another text":       {"## Notes:", "\n## Notes", true},
		"a comment beside a field":          {"status: pending\n", "status: pending  # new\n", true},
		"the title":                         {"\"a \"", "a", false},
		"a field":                           {"pending", "done", false},
		"a heading that becomes a section":  {"criteria:", "criteria", false},
		"a heading that is no more one":     {"## Acceptance criteria\n", "### Acceptance criteria\n", false},
		"a heading that ends a section now": {"##two", "## two", false},
		"fields that cannot be read":        {"status: pending\n---", "status: pending\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := project.ReadsTheSame("sample/stories/S001.md", []byte(text), []byte(strings.Replace(text, test.old, test.corrected, 1))); got != test.want {
				t.Errorf("ReadsTheSame() = %v, want %v", got, test.want)
			}
		})
	}
}
