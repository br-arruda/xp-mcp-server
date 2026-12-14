package core_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestDatabasePathIsInsideTheLocalFolderOfTheProject(t *testing.T) {
	got := core.DatabasePath("/home/user", "organization", "repository")

	want := "/home/user/.local/share/xp/organization/repository/xp.db"
	if got != want {
		t.Errorf("DatabasePath() = %q, want %q", got, want)
	}
}
