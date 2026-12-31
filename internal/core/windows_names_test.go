//go:build unix

// Windows cannot have such a name at all.

package core_test

import (
	"slices"
	"testing"
)

func TestTheCheckTellsEachNameInTheRecordsThatWindowsCannotHave(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "a")
	writeByHand(t, "sample/spikes/K001/run:me.sh", "echo\n")
	writeByHand(t, "sample/spikes/K001/aux/a.go", "a")
	writeByHand(t, "sample/spikes/K001/aux/b.go", "b")
	writeByHand(t, "sample/spikes/K001/fine.sh", "echo\n")
	writeByHand(t, "sample/spikes/K001/.gitignore", "secret?\n")
	writeByHand(t, "sample/spikes/K001/secret?", "SECRET")
	writeByHand(t, "other/a|b.md", "of another project")

	check, err := workspace.Check("")

	want := []string{
		pathOf("sample/spikes/K001/aux") + ": it is AUX, a name that Windows keeps for a device, also with an extension, so the records cannot be checked out there; rename it",
		pathOf("sample/spikes/K001/run:me.sh") + `: it has ":", which Windows does not allow in a name, so the records cannot be checked out there; rename it`,
	}
	if err != nil || !slices.Equal(check.Problems, want) {
		t.Errorf("Check() = %q (%v), want the problems\n%q", check.Problems, err, want)
	}
}
