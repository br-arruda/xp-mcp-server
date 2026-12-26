package server_test

import (
	"context"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestEveryToolSaysWhetherItOnlyReadsAndNoneIsOpenToTheWorld(t *testing.T) {
	const reads, writesOnce, writesEachTime = "reads", "writes once", "writes each time"
	// A tool missing here fails, so that what a new one does is decided when it is added.
	want := map[string]string{
		"read_backlog": reads, "read_iterations": reads, "read_iteration": reads,
		"read_item": reads, "read_text": reads, "read_settings": reads, "search_items": reads, "read_documents": reads,
		"create_project": writesOnce, "change_item_status": writesOnce, "change_item": writesOnce,
		"change_item_iteration": writesOnce, "close_iteration": writesOnce, "change_iteration": writesOnce, "change_settings": writesOnce,
		"sync_records": writesOnce, "create_iteration": writesEachTime, "create_story": writesEachTime, "create_spike": writesEachTime,
		"create_bug": writesEachTime, "change_text": writesEachTime,
	}
	gittest.IsolateFromTheUser(t)
	listed, err := connect(t, gittest.NewCheckout(t, origin)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		said := tool.Annotations
		if said == nil {
			t.Errorf("the tool %q says nothing of what it does, want its annotations", tool.Name)
			continue
		}
		var does string
		switch {
		case said.ReadOnlyHint:
			does = reads
		case said.IdempotentHint:
			does = writesOnce
		default:
			does = writesEachTime
		}
		if does != want[tool.Name] {
			t.Errorf("the tool %q says that it %s, want %q", tool.Name, does, want[tool.Name])
		}
		if !said.ReadOnlyHint && (said.DestructiveHint == nil || *said.DestructiveHint) {
			t.Errorf("the tool %q may be destructive, want none, since no tool deletes", tool.Name)
		}
		if said.OpenWorldHint == nil || *said.OpenWorldHint {
			t.Errorf("the tool %q may be open to the world, want none", tool.Name)
		}
	}
	if len(listed.Tools) != len(want) {
		t.Errorf("the server lists %d tools, want the %d this test knows", len(listed.Tools), len(want))
	}
}
