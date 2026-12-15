package core_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestASpikeDocumentWithUncertaintiesAndATimeBoxIsAcceptedKeepingUnknownFields(t *testing.T) {
	uncertainties := []any{"Does the driver offer the JSON functions?"}
	for name, document := range map[string]map[string]any{
		"the required fields":   {"uncertainties": uncertainties, "time_box": "2h"},
		"a field never defined": {"uncertainties": uncertainties, "time_box": "30min", "risk": map[string]any{"level": "high"}},
	} {
		if err := core.ValidateSpikeDocument(document); err != nil {
			t.Errorf("%s: ValidateSpikeDocument() = %v, want nil", name, err)
		}
	}
}

func TestASpikeDocumentWithoutItsUncertaintiesOrItsTimeBoxIsRefusedNamingTheMissingField(t *testing.T) {
	uncertainties := []any{"Does it work?"}
	for name, refusal := range map[string]struct {
		document map[string]any
		field    string
	}{
		"no document":                   {nil, "uncertainties"},
		"no uncertainties":              {map[string]any{"time_box": "2h"}, "uncertainties"},
		"empty uncertainties":           {map[string]any{"uncertainties": []any{}, "time_box": "2h"}, "uncertainties"},
		"uncertainties as one text":     {map[string]any{"uncertainties": "Does it work?", "time_box": "2h"}, "uncertainties"},
		"an empty uncertainty":          {map[string]any{"uncertainties": []any{"Does it work?", ""}, "time_box": "2h"}, "uncertainties"},
		"an uncertainty that is a list": {map[string]any{"uncertainties": []any{[]any{"a"}}, "time_box": "2h"}, "uncertainties"},
		"no time box":                   {map[string]any{"uncertainties": uncertainties}, "time_box"},
		"an empty time box":             {map[string]any{"uncertainties": uncertainties, "time_box": ""}, "time_box"},
		"a time box as a number":        {map[string]any{"uncertainties": uncertainties, "time_box": 2.0}, "time_box"},
	} {
		err := core.ValidateSpikeDocument(refusal.document)

		if err == nil || !strings.Contains(err.Error(), `spike`) || !strings.Contains(err.Error(), `"`+refusal.field+`"`) {
			t.Errorf("%s: ValidateSpikeDocument() = %v, want a refusal naming the spike field %q", name, err, refusal.field)
		}
	}
}

func TestASpikeDocumentCarryingAFieldTheServerWritesIsRefused(t *testing.T) {
	for _, field := range []string{"discovery", "started_at", "started_by", "discard_reason", "status_before_deletion", "deleted_at"} {
		err := core.ValidateSpikeDocument(map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "2h", field: "given"})

		if err == nil || !strings.Contains(err.Error(), `the spike field "`+field+`" is written by the server`) {
			t.Errorf("ValidateSpikeDocument() with %q = %v, want a refusal saying the server writes it", field, err)
		}
	}
}
