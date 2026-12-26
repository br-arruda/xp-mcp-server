package server_test

import (
	"strings"
	"testing"
)

func TestNoToolTakesATheme(t *testing.T) {
	session := newSession(t)
	for tool, arguments := range map[string]map[string]any{
		"create_story": {"iteration": 1, "title": "a", "acceptance_criteria": "a", "theme": "CLI"},
		"create_spike": {"iteration": 1, "title": "a", "uncertainties": "a", "time_box": "2h", "theme": "CLI"},
		"create_bug":   {"iteration": 1, "title": "a", "evidence": "a", "theme": "CLI"},
		"change_item":  {"number": 1, "version": "a", "theme": "CLI"},
	} {
		if refusal := callToolError(t, session, tool, arguments); !strings.Contains(refusal, "theme") {
			t.Errorf("%s answered %q, want the theme refused", tool, refusal)
		}
	}
}
