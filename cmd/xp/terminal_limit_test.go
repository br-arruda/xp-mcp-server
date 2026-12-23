package main_test

import (
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestARunAtATerminalEndsAtItsLimitAlsoWhileThePersonTypesWhatNothingReads(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	standInEditor(t, func(call *standin.Call) int {
		call.Sleep(20 * time.Second)
		return 0
	})
	at := startAtATerminal(t, checkout, "edit 1", columnsOfATest, rowsOfATest, false, nil)
	// More lines than a terminal keeps for a program that reads none, so the person waits to type the rest.
	go at.typesAll(strings.NewReader(strings.Repeat("\n", 64*1024)))
	over := make(chan error, 1)
	go func() {
		_, err := at.waits(time.Second)
		over <- err
	}()

	select {
	case err := <-over:
		if err == nil || !strings.Contains(err.Error(), "xp edit 1 at a terminal did not end in 1s; what was seen is\n") {
			t.Errorf("the run ended with %v, want it to say that it passed its limit, and what was seen", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the run was not ended at its limit")
	}
}
