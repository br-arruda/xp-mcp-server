package core_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestWithNoProjectTheErrorSaysToCreateOne(t *testing.T) {
	home := isolateFromTheUser(t)
	workspace := openWorkspace(t, newCheckout(t, "https://example.com/acme/sample.git"))

	_, err := workspace.CreateIteration(core.NewIteration{Label: "1", Title: "First"})

	if err == nil || !strings.Contains(err.Error(), "create one") {
		t.Errorf("CreateIteration() error = %v, want one saying to create a project", err)
	}
	assertNothingUnder(t, home)
}
