package server_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestCreateSpikeCreatesAPendingSpikeInTheOneOrderOfItsIterationKeepingItsDocument(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	document := map[string]any{
		"uncertainties": []any{"Does the driver offer the JSON functions?"},
		"time_box":      "2h",
		"risk":          map[string]any{"level": "high"},
	}

	var created item
	callTool(t, session, "create_spike", map[string]any{
		"iteration": "1", "label": "S1", "title": "Driver", "document": document,
	}, &created)

	want := item{
		ID: created.ID, Type: "spike", Iteration: "1", Label: "S1", Title: "Driver", Status: "pending",
		Position: 2, CreatedAt: created.CreatedAt, UpdatedAt: created.CreatedAt, Document: document, Version: created.Version,
	}
	if created.ID == 0 || created.CreatedAt == "" || !reflect.DeepEqual(created, want) {
		t.Errorf("create_spike returned %+v, want %+v with an id and a creation date", created, want)
	}
}

func TestASpikeIsConcludedWithItsDiscoveryThroughChangeItemStatusAndReadWithReadItemAndReadBacklog(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	startIterationWithAStory(t, session)
	for _, label := range []string{"S1", "S2"} {
		callTool(t, session, "create_spike", map[string]any{
			"iteration": "1", "label": label, "title": "Spike " + label,
			"document": map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "30min"},
		}, &struct{}{})
	}

	var started, done, read item
	var backlog map[string]any
	callTool(t, session, "change_item_status",
		map[string]any{"label": "S1", "version": versionOf(t, session, "S1"), "status": "in_progress", "by": "agent 7"}, &started)
	callTool(t, session, "change_item_status",
		map[string]any{"label": "S1", "version": started.Version, "status": "done", "discovery": "It works."}, &done)
	callTool(t, session, "read_item", map[string]any{"label": "S1"}, &read)
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	want := started
	want.Status, want.UpdatedAt, want.ClosedAt, want.Version = "done", done.ClosedAt, done.ClosedAt, done.Version
	want.Document = map[string]any{"uncertainties": []any{"Does it work?"}, "time_box": "30min", "discovery": "It works."}
	if started.Type != "spike" || started.StartedBy != "agent 7" || done.ClosedAt == "" || !reflect.DeepEqual(done, want) {
		t.Errorf("change_item_status returned %+v when started and %+v when done, want %+v", started, done, want)
	}
	if !reflect.DeepEqual(read, done) {
		t.Errorf("read_item returned %+v, want %+v", read, done)
	}
	wantBacklog := map[string]any{"project": "feature-a", "closed_iterations": float64(0), "iterations": []any{map[string]any{
		"label": "1", "title": "First", "done_items": float64(1), "discarded_items": float64(0),
		"items": []any{
			map[string]any{"type": "story", "label": "1", "title": "Only", "status": "pending"},
			map[string]any{"type": "spike", "label": "S2", "title": "Spike S2", "status": "pending", "time_box": "30min"},
		},
	}}}
	if !reflect.DeepEqual(backlog, wantBacklog) {
		t.Errorf("read_backlog returned %v, want %v", backlog, wantBacklog)
	}
}

func TestCreateSpikeDescribesTheKnownFieldsOfTheDocumentAndChangeItemStatusTheDiscovery(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, "https://example.com/acme/sample.git"))

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	schemas := map[string]struct {
		Properties map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"properties"`
	}{}
	for _, tool := range listed.Tools {
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		schema := schemas[tool.Name]
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		schemas[tool.Name] = schema
	}
	for _, field := range []string{"uncertainties", "time_box"} {
		if _, described := schemas["create_spike"].Properties["document"].Properties[field]; !described {
			t.Errorf("the document of create_spike does not describe %q: %+v", field, schemas["create_spike"])
		}
	}
	if _, described := schemas["change_item_status"].Properties["discovery"]; !described {
		t.Errorf("change_item_status does not take the argument \"discovery\": %+v", schemas["change_item_status"])
	}
}
