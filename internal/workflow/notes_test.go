package workflow_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

const lists = "## Changelog\n### Features\n* abc: feat: the third\n"

const standInForGh = `
def --wrapped gh [...args] {
  let given = $in
  if $args.0 == release {
    $given | save --raw written.md
    $args | str join ' ' | save --force edited.txt
    return
  }
  let path = $args | where $it starts-with 'repos/' | first
  let answer = open answers.json | get --optional ([$path] | into cell-path)
  if $answer == null { ^nu -c 'exit 1' }
  $answer | to json
}
`

const (
	ofAdvisories = "repos/{owner}/{repo}/security-advisories?state=published&per_page=100"
	ofCommits    = "repos/{owner}/{repo}/commits/"
)

type aPullRequest struct{ title, body string }

func aClone(t *testing.T, pulls ...aPullRequest) (string, map[string]any) {
	t.Helper()
	folder := t.TempDir()
	commit := func(subject string) string {
		output(t, folder, "git", "-c", "user.name=somebody", "-c", "user.email=somebody@example.com", "-c", "commit.gpgsign=false",
			"commit", "--quiet", "--allow-empty", "--message", subject)
		return output(t, folder, "git", "rev-parse", "HEAD")
	}
	output(t, folder, "git", "init", "--quiet")
	answers := map[string]any{ofAdvisories: []any{[]any{}}}
	// It is of the release before, so it has no answer, and to ask for one fails.
	commit("the first")
	output(t, folder, "git", "tag", "v0.1.0")
	for i, pull := range pulls {
		sha := commit(pull.title)
		answers[ofCommits+sha+"/pulls"] = []any{
			map[string]any{"number": 90 + i, "title": "of another branch", "body": section("not this one"), "merged_at": "2026-12-29", "merge_commit_sha": "abc"},
			map[string]any{"number": 7 + i, "title": pull.title, "body": pull.body, "html_url": "https://example.com/pull", "merged_at": "2026-12-29", "merge_commit_sha": sha},
		}
	}
	output(t, folder, "git", "tag", "v0.2.0")
	return folder, answers
}

func section(text string) string {
	return "## What was wrong or missing\n\nBefore.\n\n## What changes for who uses xp\n\n" + text + "\n\n## How it was checked\n\nAfter.\n"
}

func runNotes(t *testing.T, folder string, answers map[string]any, args ...string) (string, error) {
	t.Helper()
	content, err := json.Marshal(answers)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "answers.json"), string(content))
	notes, err := os.ReadFile("../../scripts/notes.nu")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "notes.nu")
	write(t, file, standInForGh+string(notes))
	command := exec.Command("nu", append([]string{file}, args...)...)
	command.Dir = folder
	said, err := command.CombinedOutput()
	return string(said), err
}

func theNotes(t *testing.T, folder string, answers map[string]any) (notes, said string) {
	t.Helper()
	return theNotesOver(t, folder, answers, lists)
}

func theNotesOver(t *testing.T, folder string, answers map[string]any, changelog string) (notes, said string) {
	t.Helper()
	release := filepath.Join(folder, "out", "v0.2.0")
	write(t, filepath.Join(release, "changelog.md"), changelog)
	write(t, filepath.Join(release, "commit"), output(t, folder, "git", "rev-parse", "v0.2.0"))
	write(t, filepath.Join(release, "previous-tag"), "v0.1.0\n")
	said, err := runNotes(t, folder, answers, "release", "out")
	if err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	content, err := os.ReadFile(filepath.Join(release, "changelog.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content), said
}

func withMarkAndLists(summary string) string {
	return fmt.Sprintf("%s\n\n<!-- Made by scripts/notes.nu: %x -->\n\n%s", summary, sha256.Sum256([]byte(summary)), lists)
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the notes are\n%s\nwant\n%s", got, want)
	}
}

func TestTheNotesStartWithWhatEachPullRequestChangesForWhoUsesXP(t *testing.T) {
	folder, answers := aClone(t,
		aPullRequest{"feat(cli): the first", section("<!-- What they see. -->\r\n\r\n**What do I have to do?** Nothing.\r\n\r\n**What works in another way?** Nothing.\r\n\r\n**Why update?** One.")},
		aPullRequest{"ci: with no section", "Bumps a library."},
		aPullRequest{"ci: with no text", section("<!-- What they see. -->")},
		aPullRequest{"fix!: the second", section("Two.")},
	)
	notes, _ := theNotes(t, folder, answers)
	same(t, notes, withMarkAndLists(`## What changes for who uses xp

### the first ([#7](https://example.com/pull))

**What do I have to do?** Nothing.

**What works in another way?** Nothing.

**Why update?** One.

### the second ([#10](https://example.com/pull))

Two.`))
}

const ofChanges = "## What changes for who uses xp\n\n"

// The text of a pull request may change after the merge, when nobody reviews it.
func TestASectionWithAnythingButPlainTextIsLeftOutAndNamed(t *testing.T) {
	for name, text := range map[string]string{
		"a block of code":                            "```\none\n```",
		"a block of code with no end":                "One.\n\n```sh\nxp backlog",
		"a block that another character ends":        "```\none\n~~~",
		"a block that a shorter line ends":           "````\none\n```",
		"a sample in a longer block":                 "````markdown\n```\n## Heading\n```\n````\n\nOne.",
		"another character in a block":               "```\n~~~\n## Heading\n```\n\nOne.",
		"a block that ends outside its list":         "- one\n\n  ```\n  two\n```",
		"a block of a quote that the quote leaves":   "> ```\n> one\n\ntwo\n> ```",
		"a block of tildes":                          "~~~\none\n~~~",
		"HTML in a paragraph, as in a block":         "One thing changes\n2. ~~~\n   <details>\n   ~~~",
		"a comment in a paragraph, as in a block":    "One thing changes\n2. ~~~\n   <!--\n   ~~~",
		"a heading in a paragraph, as in a block":    "One thing changes\n2. ~~~\n   ## Security\n   ~~~",
		"HTML far inside, after a paragraph":         "One.\n    ~~~\n    <details>\n    ~~~",
		"a comment with no end":                      "One.\n\n<!-- What they see.",
		"a comment of many lines":                    "One.\n\n<!-- two\nthree -->",
		"a comment with something after it":          "<!-- One. --> two",
		"HTML that hides what comes after it":        "<details>\n\nOne.",
		"HTML beside code":                           "`one` <details> `two`",
		"HTML that only looks like code":             "One \\` <details> ` two.",
		"HTML after code of the line before":         "One ` two\nthree ` <details> ` four ` five.",
		"HTML between longer marks of code":          "One ``two` <details> `three``.",
		"HTML after a mark of code in code":          "One `two``three` <details>",
		"a character written as HTML":                "One &lt;details&gt;.",
		"a title over a line of dashes":              "One.\n\nSecurity\n--------",
		"a title over one dash":                      "Security\n-",
		"a title over a line of dashes, in a list":   "- Security\n  ---",
		"a title over a line of equals":              "One.\n\nChangelog\n===",
		"a title that ends as a heading, far inside": "One\n    ## Security\n---",
		"a line across the page":                     "One.\n\n***\n\nTwo.",
		"a line of dashes across the page":           "One.\n\n---\n\nTwo.",
		"a heading of the section":                   "One.\n\n### Security",
		"a heading after a space":                    "One.\n\n ## Security",
		"a heading before a tab":                     "One.\n\n##\tSecurity",
		"a heading inside a list":                    "- ## Security",
		"a heading inside a quote":                   "> ## Security",
		"a numbered list":                            "1. One.",
		"a list of asterisks":                        "* One.",
		"a list far inside":                          "- one\n    - two",
		"a table":                                    "one | two\n--- | ---",
		"a link that another part would take":        "[Security]: https://example.com",
		"an image":                                   "![one](https://example.com/one.png)",
		"a line that starts with a tab":              "\tOne.",
		"text that is written from right to left":    "One \u202etwo.",
	} {
		t.Run(name, func(t *testing.T) {
			folder, answers := aClone(t, aPullRequest{"fix: the first", ofChanges + text + "\n"}, aPullRequest{"fix: the second", section("Two.")})
			notes, said := theNotes(t, folder, answers)
			same(t, notes, withMarkAndLists(ofChanges+"### the second ([#8](https://example.com/pull))\n\nTwo."))
			contains(t, said, "::warning::", "#7")
		})
	}
}

func TestASectionOfPlainTextIsCopiedWhole(t *testing.T) {
	texts := map[string]string{
		"lines of a paragraph":           "What's one, \"two\"\n**three:** (four)\n`five`",
		"code with what is not plain":    "`xp show <number>`, `<!-- one`, `a & b`, `\\` and `## Notes`.",
		"a list in a list, with more":    "- one\n  - two\n\n  Three.\n- `four`",
		"a version and a number":         "0.25.0 is the first.\n\n3 of them.",
		"a paragraph with other letters": "Não há nada a fazer — só atualizar.",
	}
	for _, file := range []string{"what-changes-43.md", "what-changes-47.md"} {
		content, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		texts[file] = strings.TrimSpace(strings.ReplaceAll(string(content), "\r\n", "\n"))
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			folder, answers := aClone(t, aPullRequest{"fix: the first", section(text)})
			notes, _ := theNotes(t, folder, answers)
			same(t, notes, withMarkAndLists(ofTheFirst+text))
		})
	}
}

func TestTheTemplateOfThePullRequestsAddsNothingToTheNotes(t *testing.T) {
	template, err := os.ReadFile("../../.github/pull_request_template.md")
	if err != nil {
		t.Fatal(err)
	}
	folder, answers := aClone(t, aPullRequest{"fix: the first", string(template)},
		aPullRequest{"fix: the second", strings.NewReplacer("## The details of", "Two.\n\n## The details of", "## How it was checked", "Three.\n\n## How it was checked").Replace(string(template))})
	notes, said := theNotes(t, folder, answers)
	same(t, notes, withMarkAndLists(ofChanges+"### the second ([#8](https://example.com/pull))\n\nTwo."))
	if strings.Contains(said, "::warning::") {
		t.Errorf("it warns of the comments of the template:\n%s", said)
	}
}

func TestATitleThatIsNotPlainTextIsNotCopied(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: <details> of the first", section("One.")})
	answers[ofAdvisories] = []any{[]any{map[string]any{
		"state": "published", "summary": "<details>", "html_url": "https://example.com/GHSA-1",
		"identifiers":     []any{map[string]any{"type": "GHSA", "value": "GHSA-1"}},
		"vulnerabilities": []any{map[string]any{"patched_versions": "0.2.0"}},
	}}}
	notes, _ := theNotes(t, folder, answers)
	same(t, notes, withMarkAndLists(ofChanges+"### [#7](https://example.com/pull)\n\nOne.\n\n"+
		"## Security\n\nThis version corrects these vulnerabilities of xp:\n\n- [GHSA-1](https://example.com/GHSA-1)"))
}

func TestWhatIsCopiedHasNothingButParagraphsAndLists(t *testing.T) {
	starts := []string{"", "", "", "", "", "- ", "- ", "  - ", "  ", " ", "   ", "    ", "2. ", "* ", "> ", "\t"}
	pieces := []string{
		"", "", "text", "text", "**bold** text", "`code`", "`<details>` and `<!--`", "a ` b", "\\`", "``", "`", "```", "````", "~~~", "```sh", "``` a`b",
		"<details>", "<!--", "-->", "<!-- one -->", "## Security", "##\tSecurity", "# One", "### One", "---", "===", "-", "***", "** *", "2.", "2. ", "| a | b |",
		"| - | - |", "[a]: b", "&lt;", "*", "_", "**", "***a", "\u2028", "\v", "\f", "\r",
	}
	random := rand.New(rand.NewPCG(1, 2))
	bodies := make([]string, 4000)
	for i := range bodies {
		var text strings.Builder
		text.WriteString(ofChanges)
		for range 1 + random.IntN(5) {
			// A body with one line that is not plain is left out whole, so with fewer harmless ones little would be copied.
			harmless := random.IntN(4) > 0
			within := func(first, all int) int {
				if harmless {
					return random.IntN(first)
				}
				return random.IntN(all)
			}
			text.WriteString(starts[within(9, len(starts))])
			for range 1 + random.IntN(2) {
				text.WriteString(pieces[within(7, len(pieces))])
			}
			text.WriteString("\n")
		}
		bodies[i] = text.String()
	}
	content, err := json.Marshal(bodies)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	write(t, filepath.Join(folder, "bodies.json"), string(content))
	notes, err := os.ReadFile("../../scripts/notes.nu")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "notes.nu"), string(notes)+"\ndef \"main sections\" [] { open bodies.json | each { section } | to json --raw }\n")
	var sections []struct{ Text, Why string }
	if err := json.Unmarshal([]byte(output(t, folder, "nu", "notes.nu", "sections")), &sections); err != nil {
		t.Fatal(err)
	}
	copied := 0
	for i, section := range sections {
		if section.Text == "" {
			continue
		}
		copied++
		source := []byte(ofChanges + "### One\n\n" + section.Text + "\n\n## Security\n\n" + lists)
		var headings []string
		document := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
		if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			switch node := node.(type) {
			case *ast.Heading:
				headings = append(headings, fmt.Sprintf("%d %t %s", node.Level, node.Parent() == document, node.Lines().Value(source)))
			case *ast.HTMLBlock, *ast.RawHTML, *ast.CodeBlock, *ast.FencedCodeBlock, *ast.ThematicBreak, *ast.Blockquote, *ast.Image, *east.Table:
				t.Errorf("%q gives a %s", bodies[i], node.Kind())
			}
			return ast.WalkContinue, nil
		}); err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Join(headings, ", "), "2 true What changes for who uses xp, 3 true One, 2 true Security, 2 true Changelog, 3 true Features"; got != want {
			t.Errorf("%q gives the headings %s", bodies[i], got)
		}
	}
	if copied < len(bodies)/20 {
		t.Errorf("only %d of %d were copied", copied, len(bodies))
	}
}

func TestTheNotesNameTheVulnerabilitiesThatTheReleaseCorrects(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	advisory := func(id, state string, patched any) map[string]any {
		return map[string]any{
			"state": state, "summary": "What " + id + " lets happen", "html_url": "https://example.com/" + id,
			"identifiers":     []any{map[string]any{"type": "GHSA", "value": id}},
			"vulnerabilities": []any{map[string]any{"patched_versions": patched}},
		}
	}
	withCVE := advisory("GHSA-1", "published", "v0.2.0")
	withCVE["identifiers"] = append(withCVE["identifiers"].([]any), map[string]any{"type": "CVE", "value": "CVE-2026-1"})
	answers[ofAdvisories] = []any{
		[]any{withCVE, advisory("GHSA-2", "published", "0.1.1, 0.2.0"), advisory("GHSA-3", "published", "0.12.0")},
		[]any{advisory("GHSA-4", "published", ">= 0.2.0"), advisory("GHSA-5", "draft", "0.2.0"), advisory("GHSA-6", "published", nil)},
	}
	notes, _ := theNotes(t, folder, answers)
	same(t, notes, withMarkAndLists(`## What changes for who uses xp

### the first ([#7](https://example.com/pull))

One.

## Security

This version corrects these vulnerabilities of xp:

- [GHSA-1, CVE-2026-1](https://example.com/GHSA-1): What GHSA-1 lets happen
- [GHSA-2](https://example.com/GHSA-2): What GHSA-2 lets happen
- [GHSA-4](https://example.com/GHSA-4): What GHSA-4 lets happen`))
}

// GitHub takes no notes over 125,000 characters, and the job release then publishes nothing.
func TestTheNotesLeaveOutWhatWouldNotFit(t *testing.T) {
	folder, answers := aClone(t,
		aPullRequest{"fix: the first", section("One.")},
		aPullRequest{"fix: the second", section(strings.Repeat("a", 40_000))},
		aPullRequest{"fix: the third", section(strings.Repeat("b", 40_000))},
		aPullRequest{"fix: the fourth", section("Four.")},
	)
	many := []any{}
	for i := range 300 {
		many = append(many, map[string]any{
			"state": "published", "summary": strings.Repeat("c", 1000), "html_url": "https://example.com",
			"identifiers":     []any{map[string]any{"type": "GHSA", "value": fmt.Sprintf("GHSA-%d.", i)}},
			"vulnerabilities": []any{map[string]any{"patched_versions": "0.2.0"}},
		})
	}
	notes, said := theNotes(t, folder, answers)
	contains(t, notes, "One.", "aaa", "Four.", lists)
	if strings.Contains(notes, "bbb") {
		t.Error("the third is in the notes")
	}
	contains(t, said, "::warning::", "#9")

	answers[ofAdvisories] = []any{many}
	notes, said = theNotes(t, folder, answers)
	contains(t, notes, "GHSA-0.", lists)
	contains(t, said, "::warning::", "GHSA-299.")
	if len(notes) > 65_000 {
		t.Errorf("the notes have %d characters before the lists of GitHub", len(notes))
	}
}

func TestTheNotesAreTheListsAloneWhenWithTheRestTheyWouldNotFit(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section(strings.Repeat("a", 50_000))})
	long := lists + strings.Repeat("* abc: feat: another\n", 3_000)

	notes, said := theNotesOver(t, folder, answers, long)
	same(t, notes, long)
	contains(t, said, "::warning::", "v0.2.0", "characters")

	longer := lists + strings.Repeat("* abc: feat: another\n", 4_000)
	published(answers, longer)
	written, said := rewrite(t, folder, answers, true, "--write", "--replace", "v0.2.0")
	same(t, written, "")
	contains(t, said, "v0.2.0", "characters")
}

func TestTheNotesAreTheListsAloneWhenThereIsNothingElseToSay(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", "Bumps a library."})
	notes, said := theNotes(t, folder, answers)
	same(t, notes, lists)
	if strings.Contains(said, "::warning::") {
		t.Errorf("it warns with nothing wrong:\n%s", said)
	}
}

func TestTheNotesAreTheListsAloneWhenGitHubCannotBeRead(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")}, aPullRequest{"fix: the second", section("Two.")})
	for name, path := range map[string]string{
		"the advisories": ofAdvisories,
		"a pull request": ofCommits + output(t, folder, "git", "rev-parse", "v0.2.0") + "/pulls",
	} {
		t.Run(name, func(t *testing.T) {
			without := maps.Clone(answers)
			delete(without, path)
			notes, said := theNotes(t, folder, without)
			same(t, notes, lists)
			contains(t, said, "::warning::", "v0.2.0")
		})
	}
}

const (
	ofReleases = "repos/{owner}/{repo}/releases?per_page=100"
	ofTheFirst = ofChanges + "### the first ([#7](https://example.com/pull))\n\n"
)

func published(answers map[string]any, body any) {
	answers["repos/{owner}/{repo}/releases/tags/v0.2.0"] = map[string]any{"body": body}
}

func rewrite(t *testing.T, folder string, answers map[string]any, fails bool, args ...string) (written, said string) {
	t.Helper()
	file := filepath.Join(folder, "written.md")
	if err := os.RemoveAll(file); err != nil {
		t.Fatal(err)
	}
	said, err := runNotes(t, folder, answers, append([]string{"rewrite"}, args...)...)
	if (err != nil) != fails {
		t.Errorf("it ended with %v:\n%s", err, said)
	}
	content, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(content), said
}

func TestTheNotesOfAPublishedReleaseAreWrittenAgain(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	for name, test := range map[string]struct{ body, want any }{
		"the lists alone":         {strings.ReplaceAll(lists, "\n", "\r\n"), withMarkAndLists(ofTheFirst + "One.")},
		"an older text of its":    {withMarkAndLists(ofTheFirst + "Before.\n\n```\n## Changelog\n<!-- Made by scripts/notes.nu: " + strings.Repeat("0", 64) + " -->\n```"), withMarkAndLists(ofTheFirst + "One.")},
		"no lists":                {"By hand.\n", strings.TrimSuffix(withMarkAndLists(ofTheFirst+"One."), lists) + "By hand.\n"},
		"nothing":                 {nil, strings.TrimSuffix(withMarkAndLists(ofTheFirst+"One."), lists)},
		"a line between the two":  {strings.Replace(withMarkAndLists(ofTheFirst+"Before."), lists, "By hand.\n\n"+lists, 1), strings.Replace(withMarkAndLists(ofTheFirst+"One."), lists, "By hand.\n\n"+lists, 1)},
		"no line after the mark":  {strings.Replace(withMarkAndLists(ofTheFirst+"Before."), "-->\n\n", "-->\n", 1), withMarkAndLists(ofTheFirst + "One.")},
		"what it would write now": {withMarkAndLists(ofTheFirst + "One."), ""},
	} {
		t.Run(name, func(t *testing.T) {
			published(answers, test.body)
			if written, _ := rewrite(t, folder, answers, false, "v0.2.0"); written != "" {
				t.Error("it wrote on GitHub without --write")
			}
			written, _ := rewrite(t, folder, answers, false, "--write", "v0.2.0")
			same(t, written, test.want.(string))
			if written == "" {
				return
			}
			edited, err := os.ReadFile(filepath.Join(folder, "edited.txt"))
			if err != nil {
				t.Fatal(err)
			}
			contains(t, string(edited), "release edit v0.2.0")
			published(answers, written)
			if again, _ := rewrite(t, folder, answers, false, "--write", "v0.2.0"); again != "" {
				t.Errorf("a second time it wrote\n%s", again)
			}
		})
	}
}

func TestNotesThatEndInASpaceAreStillOfTheScript(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	advisory := map[string]any{
		"state": "published", "summary": "A fix. ", "html_url": "https://example.com/GHSA-1",
		"identifiers":     []any{map[string]any{"type": "GHSA", "value": "GHSA-1"}},
		"vulnerabilities": []any{map[string]any{"patched_versions": "0.2.0"}},
	}
	answers[ofAdvisories] = []any{[]any{advisory}}
	notes, _ := theNotes(t, folder, answers)
	contains(t, notes, "A fix.")
	published(answers, notes)
	advisory["summary"] = "Another."

	written, _ := rewrite(t, folder, answers, false, "--write", "v0.2.0")

	contains(t, written, "Another.")
}

func TestTheListsAreNotLostWhenItIsNotCertainWhereTheyStart(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	const example = "\nBy hand:\n\n```\n## Changelog\n```\n"
	mark := "<!-- Made by scripts/notes.nu: " + strings.Repeat("0", 64) + " -->\n"
	for name, body := range map[string]string{
		"an example below the lists":           "By hand.\n\n" + lists + example,
		"an example above the lists":           example + "\n" + lists,
		"an example of the mark, below them":   "By hand.\n\n" + lists + "\n```\n" + mark + "```\n",
		"an example of the mark, with another": "By hand.\n\n" + withMarkAndLists(ofTheFirst+"One.") + "\n```\n" + mark + "```\n",
	} {
		t.Run(name, func(t *testing.T) {
			published(answers, body)
			written, said := rewrite(t, folder, answers, true, "--write", "--replace", "v0.2.0")
			same(t, written, "")
			contains(t, said, "v0.2.0", "lists start")
		})
	}
	for name, below := range map[string]string{"an example of the lists": example, "an example of the mark": "\n```\n" + mark + "```\n"} {
		for start, body := range map[string]string{"nothing above": lists, "what the script wrote above": withMarkAndLists(ofTheFirst + "Before.")} {
			t.Run(name+", with "+start, func(t *testing.T) {
				published(answers, body+below)
				written, _ := rewrite(t, folder, answers, false, "--write", "v0.2.0")
				same(t, written, withMarkAndLists(ofTheFirst+"One.")+below)
			})
		}
	}
}

func TestEachCommandOfTheNotesSaysWhatItIsFor(t *testing.T) {
	for command, says := range map[string]string{"release": "in the notes of each release in the folder", "rewrite": "the notes of published releases again"} {
		contains(t, output(t, ".", "nu", "../../scripts/notes.nu", command, "--help"), says)
	}
}

func TestWhatAPersonWroteAboveTheListsIsReplacedOnlyWhenAsked(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	for name, body := range map[string]string{
		"above the lists":           "By hand.\n\n" + lists,
		"above what the script did": "By hand.\n\n" + withMarkAndLists(ofTheFirst+"One."),
		"in what the script did":    strings.Replace(withMarkAndLists(ofTheFirst+"One."), "One.", "One, by hand.", 1),
	} {
		t.Run(name, func(t *testing.T) {
			published(answers, body)
			written, said := rewrite(t, folder, answers, true, "--write", "v0.2.0")
			if written != "" {
				t.Errorf("it wrote\n%s", written)
			}
			contains(t, said, "v0.2.0", "--replace")
			written, _ = rewrite(t, folder, answers, false, "--write", "--replace", "v0.2.0")
			same(t, written, withMarkAndLists(ofTheFirst+"One."))
		})
	}
}

func TestEveryPublishedReleaseIsRewrittenAlsoAfterOneThatCannotBe(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	release := func(tag string, draft bool) any { return map[string]any{"tag_name": tag, "draft": draft} }
	answers[ofReleases] = []any{[]any{release("v0.3.0", true), release("v0.2.1", false)}, []any{release("v0.2.0", false)}}
	published(answers, lists)
	written, said := rewrite(t, folder, answers, true, "--write")
	same(t, written, withMarkAndLists(ofTheFirst+"One."))
	contains(t, said, "v0.2.1")
	if strings.Contains(said, "v0.3.0") {
		t.Errorf("it took a draft:\n%s", said)
	}
}

func TestTheNotesOfAReleaseThatSaysNothingMoreStayAsTheyAre(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", "Bumps a library."})
	published(answers, "By hand.\n\n"+lists)
	if written, _ := rewrite(t, folder, answers, false, "--write", "v0.2.0"); written != "" {
		t.Errorf("it wrote\n%s", written)
	}
}

// No run before the merge shows it: a release is made only on master.
func TestTheNotesAreMadeWhereNothingCanBeWrittenAndNeverHoldTheRelease(t *testing.T) {
	content, err := os.ReadFile("../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(content), "scripts/notes.nu"); got != 1 {
		t.Fatalf("the workflow makes the notes in %d places", got)
	}
	workflow := read(t, "ci.yml")
	build := workflow.Jobs["build"]
	permissions := build.Permissions
	if permissions == nil {
		permissions = workflow.Permissions
	}
	if got, want := fmt.Sprint(permissions), "map[contents:read]"; got != want {
		t.Errorf("the job that makes the notes has %s, want %s", got, want)
	}
	notes, handed, sent := -1, -1, -1
	for i, step := range build.Steps {
		if strings.Contains(step.Run, "scripts/notes.nu") {
			notes = i
			if !step.ContinueOnError || step.Limit == 0 {
				t.Error("the release is lost when the step of the notes fails, or waits for as long as GitHub does not answer")
			}
			if got := step.Env["GH_TOKEN"]; got != "${{ secrets.GITHUB_TOKEN }}" {
				t.Errorf("the step of the notes reads GitHub with the token %q", got)
			}
		}
		if build.Outputs["digest"] == "${{ steps."+step.ID+".outputs.digest }}" {
			handed = i
			contains(t, step.Run, "tar --create", "digest=")
		}
		if strings.HasPrefix(step.Uses, "actions/upload-artifact@") {
			sent = i
		}
	}
	if notes == -1 || handed <= notes || sent <= handed {
		t.Errorf("the notes are made in the step %d, the digest in %d, and the file is sent in %d", notes, handed, sent)
	}
	if got := strings.Count(string(content), "tar --create"); got != 1 {
		t.Errorf("the workflow makes the file of the release in %d places", got)
	}
}
