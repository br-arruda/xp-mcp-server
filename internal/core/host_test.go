package core_test

import (
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestTheHostIsTheNameOfTheMachineUnlessAnotherIsGiven(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "a")
	machine, err := os.Hostname()
	if err != nil {
		t.Skip("the machine has no name")
	}
	t.Setenv("XP_HOST", "")

	if started := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "in_progress"}); started.StartedOn != machine {
		t.Error("the host of the start is not the name of the machine")
	}
}
