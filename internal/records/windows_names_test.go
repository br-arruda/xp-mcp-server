package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestANameThatWindowsCannotHaveIsToldWithItsRule(t *testing.T) {
	for name, says := range map[string]string{
		"a:b": `":"`, "a<b": `"<"`, "a>b": `">"`, `a"b`: `"\""`, `a\b`: `"\\"`, "a|b": `"|"`, "a?b": `"?"`, "a*b": `"*"`,
		"a\tb": "control character", "a\x7fb": "", "ends.": "ends with a dot", "ends ": "ends with a space",
		"CON": "keeps for a device", "con": "keeps for a device", "Nul.md": "keeps for a device", "aux.tar.gz": "keeps for a device",
		"PRN": "keeps for a device", "COM1": "keeps for a device", "lpt9.txt": "keeps for a device", "COM0": "keeps for a device",
		"COM¹": "keeps for a device", "LPT³": "keeps for a device",
	} {
		got := records.WindowsRefuses(name)
		if says == "" && got != "" || !strings.Contains(got, says) {
			t.Errorf("WindowsRefuses(%q) = %q, want it to say %q", name, got, says)
		}
	}
}

func TestANameThatWindowsCanHaveIsNotRefused(t *testing.T) {
	for _, name := range []string{"ação", "with space", "100%#[a]", "CONSOLE", "con-1", "COM10", "LPT", "a.b", ".gitignore", "README.md", "NULL.md", "CO.N"} {
		if got := records.WindowsRefuses(name); got != "" {
			t.Errorf("WindowsRefuses(%q) = %q, want nothing", name, got)
		}
	}
}
