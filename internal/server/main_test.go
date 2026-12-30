package server_test

import (
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	// The one of the person who runs the tests would come before the projects that they make.
	if err := os.Unsetenv("XP_PROJECT"); err != nil {
		panic(err)
	}
	os.Exit(standin.Main(m))
}
