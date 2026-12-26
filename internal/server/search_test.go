package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestSearchItemsAnswersTheItemsThatHaveEveryWordNarrowedByStatusTypeAndTag(t *testing.T) {
	session := newSession(t)
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "Two", "acceptance_criteria": "The gravação ends.", "tags": []any{"cli"}}, &struct{}{})

	type found struct {
		Items []map[string]any `json:"items"`
		Cut   string           `json:"cut"`
	}
	var answer found
	callTool(t, session, "search_items", map[string]any{"words": "ends GRAVACAO"}, &answer)
	if len(answer.Items) != 1 || answer.Cut != "" {
		t.Fatalf("search_items answered %+v, want the story 2 alone and nothing cut", answer)
	}
	for field, want := range map[string]any{"number": 2.0, "type": "story", "iteration": 1.0, "status": "pending", "priority": "normal", "title": "Two", "line": "- [ ] The gravação ends."} {
		if answer.Items[0][field] != want {
			t.Errorf("the %s of the item found = %v, want %v", field, answer.Items[0][field], want)
		}
	}
	for _, narrowed := range []map[string]any{{"status": "done"}, {"type": "bug"}, {"tags": []any{"docs"}}} {
		narrowed["words"] = "gravação"
		var none found
		if callTool(t, session, "search_items", narrowed, &none); len(none.Items) > 0 {
			t.Errorf("search_items(%v) answered %+v, want nothing", narrowed, none)
		}
	}
}

func TestSearchItemsCutsALongAnswerAndSaysHowToNarrowIt(t *testing.T) {
	session := newSession(t)
	for n := range 21 {
		callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": fmt.Sprint("Needle ", n), "acceptance_criteria": "a"}, &struct{}{})
	}

	var answer struct {
		Items []struct{} `json:"items"`
		Cut   string     `json:"cut"`
	}
	callTool(t, session, "search_items", map[string]any{"words": "needle"}, &answer)
	if len(answer.Items) != 20 || !strings.Contains(answer.Cut, "20 of the 21") || !strings.Contains(answer.Cut, "more words") {
		t.Errorf("search_items answered %d items and cut %q, want 20 of the 21 and how to narrow them", len(answer.Items), answer.Cut)
	}
}
