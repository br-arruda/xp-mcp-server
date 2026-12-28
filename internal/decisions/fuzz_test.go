package decisions

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/fuzztest"
)

// Rows that say when with one word, in which nothing can be wrong.
var asAPlainForm = regexp.MustCompile("^\\| Line \\| When \\|\n\\|---\\|---\\|\n(?:\\| `[\\pL#*:][\\pL #*:]*` \\| (?:always|optional) \\|\n)+$")

func FuzzTheFormAndADecision(f *testing.F) {
	const form = "| Line | When |\n|---|---|\n| `# ADR-<NNN> — <text>` | always |\n| `**Date:** <YYYY-MM-DD>` | always |\n| `**Status:** <text>` | optional |\n" +
		"| `## Context` | always |\n| `The question is: **<text>?**` | always |\n| `## Revisions` | when `**Status:**` says `revised` |\n"
	f.Add([]byte(form), []byte("# ADR-002 — A title\n\n**Date:** 2026-12-13\n\n**Status:** revised\n\n## Context\n\nThe question is: **what?**\n\n## Revisions\n"))
	f.Add([]byte("# A form\n\n"+form), []byte("text\r\n\r\n```\r\n## Context\r\n```\r\n\r\n## Revisions\r\n\r\n# ADR-003 — b\r\n**Date:** soon"))
	f.Add([]byte("| Line | When |\n|---|---|\n| `` | when `a` says `b` |\n"), []byte("## Context ##\n## Context\n<!--"))
	f.Add([]byte("| Line | When |\n|---|---|\n| `## Context` | always |\n| `**Date:**` | optional |\n"), []byte("## Context\n"))
	f.Fuzz(func(t *testing.T, form, decision []byte) {
		fuzztest.Limit(t)
		source := withLF(form)
		table := tableIn(source)
		if table == nil {
			if bytes.HasPrefix(source, []byte("| Line | When |\n|---|---|\n")) {
				t.Errorf("the table is not found in\n%s", source)
			}
			return
		}
		rows, err := rowsOf(table, source)
		if err != nil {
			if asAPlainForm.Match(source) {
				t.Errorf("the form is refused: %v\n%s", err, source)
			}
			checkLine(t, err.Error(), source)
			return
		}
		for _, row := range rows {
			if !bytes.Contains(source, []byte("`"+row.text+"`")) || !bytes.Contains(source, []byte(row.said)) {
				t.Errorf("the row %+v is not in the table\n%s", row, source)
			}
		}
		last := 1
		for _, problem := range (Form{rows: rows}).Problems("ADR-002-a-title.md", decision) {
			line := checkLine(t, problem, decision)
			if line < last {
				t.Errorf("the problem %q comes after one of the line %d", problem, last)
			}
			last = line
		}
	})
}

// checkLine answers the line that starts what was said, which has to be one of the content.
func checkLine(t *testing.T, said string, content []byte) int {
	t.Helper()
	start, _, _ := strings.Cut(said, ": ")
	line, err := strconv.Atoi(start)
	if err != nil || line < 1 || line > bytes.Count(content, []byte("\n"))+1 {
		t.Errorf("%q does not start with a line of the file", said)
	}
	return line
}
