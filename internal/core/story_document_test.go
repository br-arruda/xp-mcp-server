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
		"points of the scale":   {"acceptance_criteria": criteria, "points": float64(5)},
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
		"no criteria":    {"points": float64(3)},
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

func TestAStoryDocumentCarryingAFieldTheDeletionWritesIsRefused(t *testing.T) {
	for _, field := range []string{"status_before_deletion", "deleted_at"} {
		err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, field: "given"})

		if err == nil || !strings.Contains(err.Error(), `the story field "`+field+`" is written by the server`) {
			t.Errorf("ValidateStoryDocument() with %q = %v, want a refusal saying the server writes it", field, err)
		}
	}
}

func TestAStoryWithPointsAsTextIsRefusedSayingThatATimeBoxBelongsToASpike(t *testing.T) {
	for _, points := range []any{"Spike 2h", "3"} {
		err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "points": points})

		if err == nil || !strings.Contains(err.Error(), `the story field "points" must be a number`) ||
			!strings.Contains(err.Error(), "a time box belongs to a spike") {
			t.Errorf("ValidateStoryDocument() with the points %q = %v, want a refusal saying points are a number and a time box belongs to a spike", points, err)
		}
	}
}

func TestTheEstimateOfAStoryFollowsTheFibonacciScaleUpTo21(t *testing.T) {
	for _, points := range []float64{1, 2, 3, 5, 8, 13, 21} {
		if err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "points": points}); err != nil {
			t.Errorf("ValidateStoryDocument() with %v points = %v, want nil", points, err)
		}
	}
	for _, points := range []float64{0, 0.5, 4, 34, -1} {
		err := core.ValidateStoryDocument(map[string]any{"acceptance_criteria": []any{"It works."}, "points": points})

		if err == nil || !strings.Contains(err.Error(), `the story field "points"`) || !strings.Contains(err.Error(), "1, 2, 3, 5, 8, 13 or 21") {
			t.Errorf("ValidateStoryDocument() with %v points = %v, want a refusal listing 1, 2, 3, 5, 8, 13 or 21", points, err)
		}
	}
}
