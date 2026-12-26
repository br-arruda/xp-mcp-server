package handover_test

import (
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}
