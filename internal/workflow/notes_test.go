package workflow_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const lists = "## Changelog\n### Features\n* abc: feat: the third\n"

// It stands for gh: it answers what `answers.json` has for the path, fails for any other, and keeps what it is told to write.
const readsGitHub = `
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

// aClone answers the folder of a clone with v0.1.0 and, after it, v0.2.0 with one commit for each pull request, and what
// GitHub says of them.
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
	// No answer is kept for it, so to ask for it fails: it is of the release before.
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
	write(t, file, readsGitHub+string(notes))
	command := exec.Command("nu", append([]string{file}, args...)...)
	command.Dir = folder
	said, err := command.CombinedOutput()
	return string(said), err
}

// theNotes answers what the job build hands over as the notes of v0.2.0.
func theNotes(t *testing.T, folder string, answers map[string]any) (notes, said string) {
	t.Helper()
	release := filepath.Join(folder, "out", "v0.2.0")
	write(t, filepath.Join(release, "changelog.md"), lists)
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

// over answers the notes with the summary, which ends with a mark of what the script wrote, and the lists.
func over(summary string) string {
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
		aPullRequest{"feat(cli): the first", section("<!-- What they see. -->\r\n\r\nOne.\r\n\r\n```markdown\r\n## A heading of a record\r\n```\r\n\r\n**Before updating:** nothing to do.")},
		aPullRequest{"ci: with no section", "Bumps a library."},
		aPullRequest{"ci: with no text", section("<!-- What they see. -->")},
		aPullRequest{"fix!: the second", section("Two.")},
	)
	notes, _ := theNotes(t, folder, answers)
	same(t, notes, over(`## What changes for who uses xp

### the first ([#7](https://example.com/pull))

One.

`+"```markdown\n## A heading of a record\n```"+`

**Before updating:** nothing to do.

### the second ([#10](https://example.com/pull))

Two.`))
}

// The text of a pull request may change after the merge, when nobody reviews it.
func TestASectionThatWouldSpoilTheNotesBelowItIsLeftOutAndNamed(t *testing.T) {
	for name, text := range map[string]string{
		"a block of code with no end":                  "One.\n\n```sh\nxp backlog",
		"a block that another character does not end":  "```\none\n~~~",
		"a block that a shorter line does not end":     "````\none\n```",
		"a block that a line with a word does not end": "```\none\n``` two",
		"a block that ends outside its list":           "- one\n\n  ```\n  two\n```",
		"a block of a quote that the quote leaves":     "> ```\n> one\n\ntwo\n> ```",
		"a comment with no end":                        "One.\n\n<!-- What they see.",
		"HTML that hides what comes after it":          "<details>\n\nOne.",
		"HTML beside code":                             "`one` <details> `two`",
		"HTML that only looks like code":               "One \\` <details> ` two.",
		"HTML after code of the line before":           "One ` two\nthree ` <details> ` four ` five.",
		"a title over a line of dashes":                "One.\n\nSecurity\n--------",
		"a title that ends as a heading, far inside":   "One\n    ## Security\n---",
		"a title over a line of equals":                "One.\n\n- Changelog\n  ===",
	} {
		t.Run(name, func(t *testing.T) {
			folder, answers := aClone(t, aPullRequest{"fix: the first", "## What changes for who uses xp\n\n" + text + "\n"}, aPullRequest{"fix: the second", section("Two.")})
			notes, said := theNotes(t, folder, answers)
			same(t, notes, over("## What changes for who uses xp\n\n### the second ([#8](https://example.com/pull))\n\nTwo."))
			contains(t, said, "::warning::", "#7")
		})
	}
}

func TestASectionIsCopiedAsMarkdownReadsIt(t *testing.T) {
	for name, test := range map[string]struct{ text, want string }{
		"a sample in a longer block":        {"````markdown\n```\n## Heading\n```\n````\n\nOne.", ""},
		"another character in a block":      {"```\n~~~\n## Heading\n```\n\nOne.", ""},
		"a block of a list":                 {"- one\n\n  ```\n  ## Heading\n  ```\n- two", ""},
		"a block of a quote":                {"> ```\n>\n> ## Heading\n> ```", ""},
		"a sample in a list, far inside":    {"```\n    ```\n## Heading\n```", ""},
		"a comment in a block":              {"```\n<!-- one\n```", ""},
		"code with what looks like HTML":    {"`xp show <number>` and `<!-- one`, at <https://example.com>.", ""},
		"a line of dashes":                  {"One.\n\n---\n\nTwo.", ""},
		"the spaces of the first line":      {"    one\n\nTwo.", ""},
		"a comment of many lines":           {"One.\n\n<!-- two\nthree --> four", "One.\n\n\n four"},
		"a heading of the section":          {"One.\n\n### Security\n\nTwo.", "One.\n\n#### Security\n\nTwo."},
		"a heading of the last level":       {"###### One", "###### One"},
		"a heading inside a list":           {"- ## Security", "- #### Security"},
		"a heading inside a quote":          {"> #\tSecurity", "> ####\tSecurity"},
		"the next heading, after a space":   {"One.\n\n ## Security\n\nTwo.", "One."},
		"the next heading, before a tab":    {"One.\n\n##\tSecurity\n\nTwo.", "One."},
		"the next heading, of the document": {"One.\n\n# Security\n\nTwo.", "One."},
	} {
		t.Run(name, func(t *testing.T) {
			if test.want == "" {
				test.want = test.text
			}
			folder, answers := aClone(t, aPullRequest{"fix: the first", "## What changes for who uses xp\n\n" + test.text + "\n"})
			notes, _ := theNotes(t, folder, answers)
			same(t, notes, over("## What changes for who uses xp\n\n### the first ([#7](https://example.com/pull))\n\n"+test.want+""))
		})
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
	same(t, notes, over(`## What changes for who uses xp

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
	ofTheFirst = "## What changes for who uses xp\n\n### the first ([#7](https://example.com/pull))\n\n"
)

func published(answers map[string]any, body any) {
	answers["repos/{owner}/{repo}/releases/tags/v0.2.0"] = map[string]any{"body": body}
}

// rewrite answers the notes that it wrote on GitHub, if any, and what it said.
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
		"the lists alone":         {strings.ReplaceAll(lists, "\n", "\r\n"), over(ofTheFirst + "One.")},
		"an older text of its":    {over(ofTheFirst + "Before.\n\n```\n## Changelog\n<!-- Made by scripts/notes.nu: " + strings.Repeat("0", 64) + " -->\n```"), over(ofTheFirst + "One.")},
		"no lists":                {"By hand.\n", strings.TrimSuffix(over(ofTheFirst+"One."), lists) + "By hand.\n"},
		"nothing":                 {nil, strings.TrimSuffix(over(ofTheFirst+"One."), lists)},
		"a line between the two":  {strings.Replace(over(ofTheFirst+"Before."), lists, "By hand.\n\n"+lists, 1), strings.Replace(over(ofTheFirst+"One."), lists, "By hand.\n\n"+lists, 1)},
		"what it would write now": {over(ofTheFirst + "One."), ""},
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

func TestWhatAPersonWroteAboveTheListsIsReplacedOnlyWhenAsked(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	for name, body := range map[string]string{
		"above the lists":           "By hand.\n\n```\n## Changelog\n```\n\n" + lists,
		"above what the script did": "By hand.\n\n" + over(ofTheFirst+"One."),
		"in what the script did":    strings.Replace(over(ofTheFirst+"One."), "One.", "One, by hand.", 1),
	} {
		t.Run(name, func(t *testing.T) {
			published(answers, body)
			written, said := rewrite(t, folder, answers, true, "--write", "v0.2.0")
			if written != "" {
				t.Errorf("it wrote\n%s", written)
			}
			contains(t, said, "v0.2.0", "--replace")
			written, _ = rewrite(t, folder, answers, false, "--write", "--replace", "v0.2.0")
			same(t, written, over(ofTheFirst+"One."))
		})
	}
}

func TestEveryPublishedReleaseIsRewrittenAlsoAfterOneThatCannotBe(t *testing.T) {
	folder, answers := aClone(t, aPullRequest{"fix: the first", section("One.")})
	release := func(tag string, draft bool) any { return map[string]any{"tag_name": tag, "draft": draft} }
	answers[ofReleases] = []any{[]any{release("v0.3.0", true), release("v0.2.1", false)}, []any{release("v0.2.0", false)}}
	published(answers, lists)
	written, said := rewrite(t, folder, answers, true, "--write")
	same(t, written, over(ofTheFirst+"One."))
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
