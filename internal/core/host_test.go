package core_test

import (
	"fmt"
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

func TestTheGivenNameOfTheHostTakesOneLineWithNoSpacesAroundIt(t *testing.T) {
	workspace := newProject(t)
	machine, err := os.Hostname()
	if err != nil {
		t.Skip("the machine has no name")
	}
	for given, want := range map[string]string{" laptop \n": "laptop", "my\nlaptop": "my laptop", " \t\n": machine} {
		number := fmt.Sprint(createStory(t, workspace, "1", "a").Number)
		t.Setenv("XP_HOST", given)

		changeStatus(t, workspace, core.StatusChange{Number: number, Status: "in_progress"})

		if got := readItem(t, workspace, number).StartedOn; got != want {
			t.Errorf("with the name %q the start is not on the host that is wanted", given)
		}
	}
}
