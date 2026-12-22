package tree_test

import (
	"context"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

// Windows has no way to ask a process to end.
func whenAskedToEnd(string) {}

func TestWhatAKilledXPStartedIsNotLeftAndItsLockIsFree(t *testing.T) {
	said, path := killedXP(t)

	said.checkNothingIsLeft(t, "xp was killed")
	waitForTheLock(t, path, "after xp was killed, with nothing that it started left")
}

func TestAProgramDoesNothingBeforeItIsInItsJob(t *testing.T) {
	ctx, reachTheLimit := context.WithCancel(context.Background())
	defer reachTheLimit()
	cmd := chain(ctx, 2)
	said := hear(t, cmd)
	saidBeforeTheJob := 0
	tree.BetweenStartAndJob(t, func() {
		time.Sleep(500 * time.Millisecond)
		saidBeforeTheJob = len(said.lines)
	})
	ended := make(chan error, 1)
	go func() { ended <- tree.Run(cmd, tree.Kill) }()
	said.waitUp(t, 2)
	reachTheLimit()
	_ = waitFor(t, ended, "the command that was cut")

	if saidBeforeTheJob != 0 {
		t.Errorf("in the half second before it was put in its job the program said %d lines, want it suspended until then", saidBeforeTheJob)
	}
	said.checkNothingIsLeft(t, "the limit")
}

func TestALimitReachedBeforeAProgramIsInItsJobStillEndsIt(t *testing.T) {
	ctx, reachTheLimit := context.WithCancel(context.Background())
	defer reachTheLimit()
	cmd := chain(ctx, 2)
	said := hear(t, cmd)
	tree.BetweenStartAndJob(t, func() {
		reachTheLimit()
		// The command is told of its limit by another goroutine.
		time.Sleep(200 * time.Millisecond)
	})

	if err := tree.Run(cmd, tree.Kill); err == nil {
		t.Error("Run() of a command whose limit came before its job = nil, want an error")
	}

	said.checkNothingIsLeft(t, "the limit")
}
