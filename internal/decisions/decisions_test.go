package decisions_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/decisions"
)

const model = "# ADR-001 — How the decisions are recorded\n\n" +
	"The table of another subject comes first.\n\n| Name | When |\n|---|---|\n| a | b |\n\n" +
	"```markdown\n| Line | When |\n|---|---|\n| `# An example` | always |\n```\n\n" +
	"| Line | When |\n|---|---|\n" +
	"| `# ADR-<NNN> — <text>` | always |\n" +
	"| `**Date:** <YYYY-MM-DD>` | always |\n" +
	"| `**Status:** <text>` | always |\n" +
	"| `**Owner:** <text>` | optional |\n" +
	"| `## Context` | always |\n" +
	"| `The question is: **<text>?**` | always |\n" +
	"| `## Alternatives considered` | always |\n" +
	"| `## Decision` | always |\n" +
	"| `## Consequences` | always |\n" +
	"| `## Revisions` | when `**Status:**` says `revised` |\n"

const sound = `# ADR-002 — A title

**Date:** 2026-12-13

**Status:** Accepted

## Context

Something came up.

The question is: **what is done about it?**

### Free

## Alternatives considered

**One.** It won.

## Decision

It is done.

## Consequences

- It is done.
`

const revised = "**Status:** Accepted. Last revised on 2026-12-14."

const revisions = "\n## Revisions\n\n- **2026-12-14:** another one won.\n"

// folderWith answers a folder of decisions with the file that says the form.
func folderWith(t *testing.T, form string) string {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "ADR-001-form.md"), []byte(form), 0o600); err != nil {
		t.Fatal(err)
	}
	return folder
}

func formOf(t *testing.T, text string) decisions.Form {
	t.Helper()
	form, err := decisions.FormIn(folderWith(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return form
}

func TestADecisionInTheFormOfTheTableHasNothingToCorrect(t *testing.T) {
	form := formOf(t, model)
	for name, text := range map[string]string{
		"sound":                 sound,
		"with an optional line": strings.Replace(sound, "Accepted\n", "Accepted\n\n**Owner:** the team\n", 1),
		"revised":               strings.Replace(sound, "**Status:** Accepted", revised, 1) + revisions,
		"with a word that has the one of the revision in it": strings.Replace(sound, "Accepted", "Accepted, unrevised", 1),
		"with the lines of Windows":                          strings.ReplaceAll(sound, "\n", "\r\n"),
		"with code that looks like sections and lines": strings.Replace(sound, "### Free",
			"```markdown\n## Notes\nThe question is: **another?**\n```\n\n<!--\n## Hidden\n-->", 1),
	} {
		if found := form.Problems("ADR-002-a-title.md", []byte(text)); len(found) > 0 {
			t.Errorf("%s: found %q, want nothing", name, found)
		}
	}
}

func TestEachDepartureFromTheTableIsToldWithItsLineAndWhatToDo(t *testing.T) {
	form := formOf(t, model)
	for name, c := range map[string]struct {
		old, with string
		want      []string
	}{
		"another number": {"# ADR-002", "# ADR-003",
			[]string{"1: this line is not `# ADR-<NNN> — <text>`, where `<NNN>` is 002, as in the name of the file; correct it"}},
		"no title": {"# ADR-002 — A title\n\n", "",
			[]string{"1: there is no `# ADR-<NNN> — <text>`; write it at the top"}},
		"no date": {"**Date:** 2026-12-13\n\n", "",
			[]string{"1: there is no `**Date:** <YYYY-MM-DD>`; write it below `# ADR-<NNN> — <text>`"}},
		"a date that is no day": {"2026-12-13", "2026-02-30",
			[]string{"3: this line is not `**Date:** <YYYY-MM-DD>`; correct it"}},
		"a status in two lines": {"Accepted\n", "Accepted\nby the team\nand others\n",
			[]string{"6: what starts here is not in the form; take it out, or put it in one of the sections"}},
		"an empty status": {"**Status:** Accepted", "**Status:**",
			[]string{"5: this line is not `**Status:** <text>`; correct it"}},
		"lines out of order": {"**Date:** 2026-12-13\n\n**Status:** Accepted", "**Status:** Accepted\n\n**Date:** 2026-12-13",
			[]string{"5: `**Date:** <YYYY-MM-DD>` comes after `**Status:** <text>`; put it before"}},
		"no question": {"The question is: **what is done about it?**", "What is done?",
			[]string{"7: there is no `The question is: **<text>?**` in this section; write it, in a line of its own"}},
		"two questions": {"### Free", "The question is: **what else?**",
			[]string{"13: `The question is: **<text>?**` is there more than once; keep one"}},
		"a question with more in its line": {"about it?**", "about it?** And more.",
			[]string{"11: this line is not `The question is: **<text>?**`; correct it"}},
		"a section left over": {"## Consequences", "## Notes\n\nA note.\n\n## Consequences",
			[]string{"23: the section `## Notes` is not in the form; take it out, or make it one of level 3 inside another"}},
		"an underlined section left over": {"## Consequences", "Notes\n---\n\n## Consequences",
			[]string{"23: the section `## Notes` is not in the form; take it out, or make it one of level 3 inside another"}},
		"another title below": {"## Consequences", "# Notes\n\n## Consequences",
			[]string{"23: the section `# Notes` is not in the form; take it out, or make it one of level 3 inside another"}},
		"a section missing": {"## Decision\n\nIt is done.\n\n", "",
			[]string{"15: there is no `## Decision`; write it below `## Alternatives considered`"}},
		"a section twice": {"## Consequences", "## Decision\n\n## Consequences",
			[]string{"23: `## Decision` is there more than once; keep one"}},
		"sections out of order": {"## Decision\n\nIt is done.\n\n## Consequences", "## Consequences\n\n## Decision",
			[]string{"21: `## Decision` comes after `## Consequences`; put it before"}},
		"revised with no revisions": {"**Status:** Accepted", revised,
			[]string{"5: this line says `revised`, and there is no `## Revisions`; write it below `## Consequences`, or correct this line"}},
		"revised, with a capital, and no revisions": {"**Status:** Accepted", "**Status:** Revised on 2026-12-14",
			[]string{"5: this line says `revised`, and there is no `## Revisions`; write it below `## Consequences`, or correct this line"}},
		"revisions and not revised": {"- It is done.\n", "- It is done.\n" + revisions,
			[]string{"27: `## Revisions` is there, and `**Status:** <text>` does not say `revised`; say it there, or take this out"}},
		"several at once, in the order of the file": {"**Date:** 2026-12-13\n\n**Status:** Accepted\n\n## Context", "**Status:** Accepted\n\n## Notes",
			[]string{
				"1: there is no `**Date:** <YYYY-MM-DD>`; write it below `# ADR-<NNN> — <text>`",
				"3: there is no `## Context`; write it below `**Status:** <text>`",
				"5: the section `## Notes` is not in the form; take it out, or make it one of level 3 inside another",
			}},
	} {
		text := strings.Replace(sound, c.old, c.with, 1)
		if text == sound {
			t.Fatalf("%s: %q is not in the text", name, c.old)
		}

		found := form.Problems("ADR-002-a-title.md", []byte(text))

		if !slices.Equal(found, c.want) {
			t.Errorf("%s: found\n%s\nwant\n%s", name, strings.Join(found, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestAFileWithNoNumberInItsNameIsToldSo(t *testing.T) {
	found := formOf(t, model).Problems("a-title.md", []byte(sound))

	if want := []string{"1: the name of the file has no number, which `# ADR-<NNN> — <text>` asks for; give it one"}; !slices.Equal(found, want) {
		t.Errorf("found %q, want %q", found, want)
	}
}

func TestTheTableOfTheProjectIsTheOneSourceOfTheForm(t *testing.T) {
	form := formOf(t, "# Decisão 1\n\n| Line | When |\n|:--|:-:|\n| `# Decisão <NNN>: <text>` | always |\n| `Estado: <text>` | always |\n"+
		"| `## Contexto` | always |\n| `## Decisão` | always |\n| `## Revisões` | when `Estado:` says `revista` |\n")

	right := form.Problems("0007.md", []byte("# Decisão 0007: Um título\nEstado: aceita, revista\n## Contexto\n## Decisão\n## Revisões\n"))
	wrong := form.Problems("0007.md", []byte("# Decisão 0007: Um título\nEstado: aceita\n## Context\n## Decisão\n"))

	if len(right) > 0 {
		t.Errorf("found %q, want nothing", right)
	}
	if want := []string{
		"2: there is no `## Contexto`; write it below `Estado: <text>`",
		"3: the section `## Context` is not in the form; take it out, or make it one of level 3 inside another",
	}; !slices.Equal(wrong, want) {
		t.Errorf("found %q, want %q", wrong, want)
	}
}

func TestAFolderWithNoTableHasNoForm(t *testing.T) {
	for name, folder := range map[string]string{"no table": folderWith(t, sound), "no folder": filepath.Join(t.TempDir(), "none")} {
		if form, err := decisions.FormIn(folder); err != nil || form.File != "" {
			t.Errorf("%s: answered %q and %v, want no form", name, form.File, err)
		}
	}
}

func TestATableThatCannotBeFollowedIsRefusedWithTheRowToCorrect(t *testing.T) {
	const head = "| Line | When |\n|---|---|\n"
	for name, c := range map[string]struct{ table, want string }{
		"another word":     {head + "| `## Context` | sometimes |\n", ":3: this row does not say when; write `always`, `optional` or when `<start of a line>` says `<word>`"},
		"no code":          {head + "| ## Context | always |\n", ":3: this row has no line between backticks"},
		"a line not in it": {head + "| `## Context` | when `**Status:**` says `revised` |\n", ":3: no row of the table starts with `**Status:**`"},
		"not UTF-8":        {head + "| `## Caf\xe9` | always |\n", ":3: this row has bytes that are not UTF-8 text; save the file as UTF-8"},
		"no row":           {head, ":1: the table has no row"},
	} {
		folder := folderWith(t, c.table)

		_, err := decisions.FormIn(folder)

		if want := filepath.Join(folder, "ADR-001-form.md") + c.want; err == nil || err.Error() != want {
			t.Errorf("%s: refused with %v, want %s", name, err, want)
		}
	}
}

func TestTwoFilesWithTheTableAreRefusedByTheirNames(t *testing.T) {
	folder := folderWith(t, model)
	if err := os.WriteFile(filepath.Join(folder, "ADR-009-form.md"), []byte(model), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := decisions.FormIn(folder)

	want := "both " + filepath.Join(folder, "ADR-001-form.md") + " and " + filepath.Join(folder, "ADR-009-form.md") +
		" have the table `| Line | When |` that says the form of the decisions; keep it in one"
	if err == nil || err.Error() != want {
		t.Errorf("refused with %v, want %s", err, want)
	}
}

func TestEveryDecisionOfThisProjectHasTheFormThatItDecided(t *testing.T) {
	folder := filepath.Join("..", "..", "docs", "decisions")
	form, err := decisions.FormIn(folder)
	if err != nil || form.File == "" {
		t.Fatalf("the form is of the file %q, with error %v; want one", form.File, err)
	}
	files, err := filepath.Glob(filepath.Join(folder, "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("found the decisions %q, with error %v; want some", files, err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range form.Problems(file, content) {
			t.Errorf("%s:%s", file, problem)
		}
	}
}
