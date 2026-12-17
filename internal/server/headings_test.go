package server_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTheToolsSayOfTheHeadingsOfASectionOnlyWhatIsRefused(t *testing.T) {
	session := newSession(t)
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	said := 0
	for _, tool := range listed.Tools {
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		said += strings.Count(string(schema), "without headings of level 2")
		if strings.Contains(string(schema), "level 1") {
			t.Errorf("%s says that a heading of level 1 is refused", tool.Name)
		}
	}

	if said != 4 {
		t.Errorf("%d arguments say that a heading of level 2 is refused, want the criteria, the evidence, the uncertainties and the findings", said)
	}
	story := map[string]any{"iteration": 1, "title": "Two", "acceptance_criteria": "# One\n\nIt works."}
	callTool(t, session, "create_story", story, &struct{}{})
	story["acceptance_criteria"] = "## Two\n\nIt works."
	if refused := callToolError(t, session, "create_story", story); !strings.Contains(refused, "heading of level 2") {
		t.Errorf("a heading of level 2 was refused with %q, want it named", refused)
	}
}
