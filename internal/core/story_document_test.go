package core_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestAStoryDocumentWithAcceptanceCriteriaIsAcceptedWithOrWithoutTheOptionalFields(t *testing.T) {
	criteria := []any{"The project is created."}
	for name, document := range map[string]map[string]any{
		"criteria only":         {"acceptance_criteria": criteria},
		"points as free text":   {"acceptance_criteria": criteria, "points": "Spike 2h"},
		"points as a number":    {"acceptance_criteria": criteria, "points": float64(5)},
		"theme and origin":      {"acceptance_criteria": criteria, "theme": "Storage", "origin": "Planning game"},
		"a field never defined": {"acceptance_criteria": criteria, "risk": map[string]any{"level": "high"}},
	} {
		if err := core.ValidateStoryDocument(document); err != nil {
			t.Errorf("%s: ValidateStoryDocument() = %v, want nil", name, err)
		}
	}
}

func TestAStoryDocumentWithoutAcceptanceCriteriaIsRefusedNamingTheField(t *testing.T) {
	for name, document := range map[string]map[string]any{
		"no document":    nil,
		"no criteria":    {"points": "3"},
		"empty criteria": {"acceptance_criteria": []any{}},
	} {
		err := core.ValidateStoryDocument(document)
		if err == nil || !strings.Contains(err.Error(), `"acceptance_criteria"`) {
			t.Errorf("%s: ValidateStoryDocument() = %v, want an error naming \"acceptance_criteria\"", name, err)
		}
	}
}

func TestAStoryDocumentWithAKnownFieldOfTheWrongKindIsRefusedNamingTheField(t *testing.T) {
	for field, document := range map[string]map[string]any{
		"acceptance_criteria": {"acceptance_criteria": "The project is created."},
		"points":              {"acceptance_criteria": []any{"It works."}, "points": []any{"3"}},
		"theme":               {"acceptance_criteria": []any{"It works."}, "theme": 7.0},
		"origin":              {"acceptance_criteria": []any{"It works."}, "origin": true},
	} {
		err := core.ValidateStoryDocument(document)
		if err == nil || !strings.Contains(err.Error(), `"`+field+`"`) {
			t.Errorf("ValidateStoryDocument(%v) = %v, want an error naming %q", document, err, field)
		}
	}
	if err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works.", ""}}); err == nil {
		t.Error("ValidateStoryDocument() with an empty criterion = nil, want a refusal")
	}
}

func TestAStoryDocumentCarryingTheStartDateIsRefusedBecauseOnlyTheServerWritesIt(t *testing.T) {
	err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "started_at": "2026-01-01"})

	if err == nil || !strings.Contains(err.Error(), `"started_at"`) || !strings.Contains(err.Error(), "server") {
		t.Errorf("ValidateStoryDocument() = %v, want an error naming \"started_at\" as written by the server", err)
	}
}

func TestAStoryDocumentCarryingTheDiscardReasonIsRefusedBecauseOnlyTheServerWritesIt(t *testing.T) {
	err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "discard_reason": "Obsolete"})

	if err == nil || !strings.Contains(err.Error(), `"discard_reason"`) || !strings.Contains(err.Error(), "server") {
		t.Errorf("ValidateStoryDocument() = %v, want an error naming \"discard_reason\" as written by the server", err)
	}
}

func TestAStoryDocumentCarryingWhoStartedItIsRefusedBecauseOnlyTheServerWritesIt(t *testing.T) {
	err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "started_by": "agent 7"})

	if err == nil || !strings.Contains(err.Error(), `"started_by"`) || !strings.Contains(err.Error(), "server") {
		t.Errorf("ValidateStoryDocument() = %v, want an error naming \"started_by\" as written by the server", err)
	}
}
