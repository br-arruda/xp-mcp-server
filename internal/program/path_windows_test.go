package program_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

func TestAProgramOfAnEntryThatIsADriveAloneIsOfTheCurrentFolderAndWaitsForTheConfirmation(t *testing.T) {
	folder := t.TempDir()
	t.Chdir(folder)
	path := put(t, folder)
	t.Setenv("PATH", filepath.VolumeName(folder))

	err := program.Command(t.Context(), "tool").Run()
	if !errors.Is(err, exec.ErrDot) {
		t.Errorf("Run() error = %v, want %v", err, exec.ErrDot)
	}
	checkHolds(t, err, []string{path, program.Flag("tool", path)})
}
