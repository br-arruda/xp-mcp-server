package server_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"go.yaml.in/yaml/v4"
)

const skillFolder = "../../skills/xp"

// smallSkills are the skills beside the skill xp, with what the description of each names, the tools that it needs,
// whether it hands the work to other agents and whether only the person calls it.
var smallSkills = map[string]struct {
	described string
	tools     []string
	delegates bool
	typed     bool
}{
	"xp-backlog":  {"the MCP server `xp`", []string{"search_items", "read_backlog", "read_settings", "create_story", "create_spike", "change_text"}, false, false},
	"xp-contract": {"contract", []string{"read_settings"}, false, false},
	"xp-wave":     {"only when the person calls it", []string{"read_backlog"}, true, true},
}

func smallSkillFolder(name string) string { return filepath.Join("../../skills", name) }

func TestTheSkillThatGoesWithTheServerIsNamedXpAndDescribed(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(skillFolder, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}

	fields := frontMatter(t, string(content))

	if fields["name"] != "xp" {
		t.Errorf("the front matter has name %q, want xp", fields["name"])
	}
	if fields["description"] == "" {
		t.Error("the front matter has no description")
	}
}

func TestTheSkillCitesEveryToolOfTheServerAndNoOther(t *testing.T) {
	registered := registeredTools(t)

	cited := citedTools(t, skillFolder)

	for name, files := range cited {
		if !registered[name] {
			t.Errorf("the skill cites %q in %s, a tool the server does not register", name, strings.Join(files, ", "))
		}
	}
	for name := range registered {
		if _, found := cited[name]; !found {
			t.Errorf("the server registers %q, a tool the skill never cites", name)
		}
	}
}

func registeredTools(t *testing.T) map[string]bool {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, tool := range listed.Tools {
		registered[tool.Name] = true
	}
	return registered
}

func TestEachSmallSkillIsNamedAsItsFolderAndDescribed(t *testing.T) {
	for name, small := range smallSkills {
		content, err := os.ReadFile(filepath.Join(smallSkillFolder(name), "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}

		fields := frontMatter(t, string(content))

		if fields["name"] != name {
			t.Errorf("the front matter has name %q, want %s", fields["name"], name)
		}
		if !strings.Contains(fields["description"], small.described) {
			t.Errorf("the front matter of %s has description %q, which does not name %s", name, fields["description"], small.described)
		}
	}
}

// Claude Code reads the first key and Codex the second; without them the description is in the context of every session.
func TestASkillThatOnlyThePersonCallsIsKeptOutOfTheContextOfBothAssistantsAndNoOtherIs(t *testing.T) {
	for name, small := range smallSkills {
		content, err := os.ReadFile(filepath.Join(smallSkillFolder(name), "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if kept := frontMatter(t, string(content))["disable-model-invocation"] == "true"; kept != small.typed {
			t.Errorf("the front matter of %s has disable-model-invocation %v, want %v", name, kept, small.typed)
		}

		var codex struct {
			Policy struct {
				Implicit *bool `yaml:"allow_implicit_invocation"`
			}
		}
		content, err = os.ReadFile(filepath.Join(smallSkillFolder(name), "agents", "openai.yaml"))
		if err != nil && (small.typed || !os.IsNotExist(err)) {
			t.Errorf("the file of %s for Codex cannot be read: %v", name, err)
		}
		if err := yaml.Unmarshal(content, &codex); err != nil {
			t.Errorf("the file of %s for Codex is not YAML: %v", name, err)
		}
		if kept := codex.Policy.Implicit != nil && !*codex.Policy.Implicit; kept != small.typed {
			t.Errorf("the file of %s for Codex has allow_implicit_invocation false: %v, want %v", name, kept, small.typed)
		}
	}
}

func TestTheSkillCallsTheOneOfTheContractAtTheSecondCorrectionOfTheSameBehaviour(t *testing.T) {
	for file, paragraph := range paragraphs(t, skillFolder) {
		for line := range strings.SplitSeq(paragraph, "\n") {
			if file == "SKILL.md" && strings.Contains(line, "`xp-contract`") && strings.Contains(line, "the same behaviour a second time") {
				return
			}
		}
	}
	t.Error("SKILL.md does not say to use `xp-contract` when the user corrects the same behaviour a second time")
}

// The names of the tools and of the field mark the steps, because a heading may be reworded.
func TestARefinementSearchesThenWritesInTheItemThenBringsAlternativesAndOnlyThenWritesTheAcceptance(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(skillFolder, "references", "refinement.md"))
	if err != nil {
		t.Fatal(err)
	}
	after := string(content)
	for _, step := range []string{"`search_items`", "`change_text`", "alternatives", "`acceptance_criteria`"} {
		_, rest, found := strings.Cut(after, step)
		if !found {
			t.Fatalf("refinement.md does not have %s after the steps that come before it", step)
		}
		after = rest
	}
}

func TestEachSmallSkillCitesOnlyToolsOfTheServerAndTheOnesThatItNeeds(t *testing.T) {
	registered := registeredTools(t)

	for skill, small := range smallSkills {
		cited := citedTools(t, smallSkillFolder(skill))

		for name := range cited {
			if !registered[name] {
				t.Errorf("the skill %s cites %q, a tool the server does not register", skill, name)
			}
		}
		for _, name := range small.tools {
			if _, found := cited[name]; !found {
				t.Errorf("the skill %s does not cite %q", skill, name)
			}
		}
	}
}

func TestEveryFieldASmallSkillGivesToAToolIsInTheInputOfThatTool(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	session := connect(t, gittest.NewCheckout(t, origin))
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]map[string]any{}
	for _, tool := range listed.Tools {
		encoded, err := json.Marshal(tool.InputSchema)
		var schema struct{ Properties map[string]any }
		if err != nil || json.Unmarshal(encoded, &schema) != nil {
			t.Fatalf("the input schema of %s cannot be read: %v", tool.Name, err)
		}
		fields[tool.Name] = schema.Properties
	}

	for name := range smallSkills {
		for file, unit := range listItems(t, smallSkillFolder(name)) {
			tools := toolName.FindAllString(unit, -1)
			if len(slices.Compact(slices.Sorted(slices.Values(tools)))) != 1 {
				continue
			}
			for _, code := range inlineCode.FindAllStringSubmatch(unit, -1) {
				if field := code[1]; fieldName.MatchString(field) && field != tools[0] && !strings.Contains(unit, "the MCP server `"+field+"`") {
					if _, found := fields[tools[0]][field]; !found {
						t.Errorf("%s of %s gives %q to %s, whose input has no such field:\n%s", file, name, field, tools[0], unit)
					}
				}
			}
		}
	}
}

var fieldName = regexp.MustCompile(`^[a-z][a-z_]*$`)

// listItems yields each paragraph of the skill split at its items of a list, so that each names one call.
func listItems(t *testing.T, folder string) func(func(string, string) bool) {
	t.Helper()
	item := regexp.MustCompile(`(?m)^(?:- |\d+\. )`)
	return func(yield func(string, string) bool) {
		for file, paragraph := range paragraphs(t, folder) {
			starts := item.FindAllStringIndex(paragraph, -1)
			if len(starts) == 0 || starts[0][0] != 0 {
				starts = append([][]int{{0, 0}}, starts...)
			}
			for n, start := range starts {
				end := len(paragraph)
				if n+1 < len(starts) {
					end = starts[n+1][0]
				}
				if !yield(file, paragraph[start[0]:end]) {
					return
				}
			}
		}
	}
}

func TestASmallSkillDelegatesOnlyWhenItIsForThatAndPointsOnlyToFilesOfTheSkillXp(t *testing.T) {
	for name, small := range smallSkills {
		for file, paragraph := range paragraphs(t, smallSkillFolder(name)) {
			if !small.delegates && subagentWords.MatchString(strings.Join(strings.Fields(paragraph), " ")) {
				t.Errorf("%s of %s hands the work to another agent:\n%s", file, name, paragraph)
			}
			if speaksOfAnUnnamedSubagent(paragraph) {
				t.Errorf("%s of %s speaks of a subagent without pointing to \"Which subagent\":\n%s", file, name, paragraph)
			}
			// An install under another name renames the agents only in the skill xp.
			if strings.Contains(paragraph, "`xp-writer`") || strings.Contains(paragraph, "`xp-reviewer`") {
				t.Errorf("%s of %s names an agent, which may be installed under another name:\n%s", file, name, paragraph)
			}
			for _, link := range markdownLink.FindAllStringSubmatch(paragraph, -1) {
				target, found := strings.CutPrefix(link[1], "../xp/")
				if _, err := os.Stat(filepath.Join(skillFolder, target)); !found || err != nil {
					t.Errorf("%s of %s points to %s, which is not a file of the skill xp beside it (%v)", file, name, link[1], err)
				}
			}
		}
	}
}

var markdownLink = regexp.MustCompile(`\]\(([^)]+)\)`)

var (
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	toolName   = regexp.MustCompile(`\b(?:create|read|change|close|sync|search)_[a-z0-9_]*[a-z0-9]\b`)
)

func citedTools(t *testing.T, folder string) map[string][]string {
	t.Helper()
	cited := map[string][]string{}
	for file, paragraph := range paragraphs(t, folder) {
		for _, code := range inlineCode.FindAllStringSubmatch(paragraph, -1) {
			for _, name := range toolName.FindAllString(code[1], -1) {
				if !slices.Contains(cited[name], file) {
					cited[name] = append(cited[name], file)
				}
			}
		}
	}
	return cited
}

func frontMatter(t *testing.T, content string) map[string]string {
	t.Helper()
	rest, found := strings.CutPrefix(content, "---\n")
	if !found {
		t.Fatal("the file does not open with a front matter")
	}
	block, _, found := strings.Cut(rest, "\n---\n")
	if !found {
		t.Fatal("the front matter is not closed")
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(block, "\n") {
		key, value, _ := strings.Cut(line, ":")
		fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return fields
}

func TestTheWriterAndTheReviewerUpdateTheItemByTheServer(t *testing.T) {
	for _, file := range []string{"writer.md", "reviewer.md"} {
		content, err := os.ReadFile(filepath.Join(skillFolder, "references", file))
		if text := string(content); err != nil || strings.Contains(text, "not call the xp server") || !strings.Contains(text, "by the tools of the xp server") {
			t.Errorf("%s does not have its reader update the item by the server (%v)", file, err)
		}
	}
}

func TestWhichSubagentNamesTheWriterAndTheReviewer(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(skillFolder, "references", "navigator.md"))
	if err != nil {
		t.Fatal(err)
	}
	if missing := unnamedInWhichSubagent(string(content)); len(missing) > 0 {
		t.Errorf("the section \"Which subagent\" of navigator.md does not name %v", missing)
	}
}

func TestEmptyingWhichSubagentLeavesItsAgentsUnnamed(t *testing.T) {
	emptied := "## Which subagent\n\nThe writer is any subagent that can edit files.\n\n## On the way back\n\n`xp-writer` `xp-reviewer`\n"
	if missing := unnamedInWhichSubagent(emptied); !slices.Equal(missing, []string{"`xp-writer`", "`xp-reviewer`"}) {
		t.Errorf("an emptied section leaves %v unnamed, want both agents", missing)
	}
}

// unnamedInWhichSubagent gives the agents that the section "Which subagent" of the text does not name.
func unnamedInWhichSubagent(text string) []string {
	_, section, _ := strings.Cut(text, "\n## Which subagent\n")
	section, _, _ = strings.Cut(section, "\n## ")
	var missing []string
	for _, agent := range []string{"`xp-writer`", "`xp-reviewer`"} {
		if !strings.Contains(section, agent) {
			missing = append(missing, agent)
		}
	}
	return missing
}

func TestEveryParagraphThatSpeaksOfASubagentNamesTheAgentOrPointsToWhichSubagent(t *testing.T) {
	for file, paragraph := range paragraphs(t, skillFolder) {
		if speaksOfAnUnnamedSubagent(paragraph) {
			t.Errorf("%s speaks of a subagent without naming the agent nor pointing to \"Which subagent\":\n%s", file, paragraph)
		}
	}
}

func TestOnlyAParagraphThatNamesTheAgentOrPointsToWhichSubagentMaySpeakOfASubagent(t *testing.T) {
	for paragraph, unnamed := range map[string]bool{
		"Spawn a reviewer subagent to attack it.":                         true,
		"Delegate it to a subagent.":                                      true,
		"Pass the change to a reviewer.":                                  true,
		"Ask the writer to implement the story.":                          true,
		"Have a new reviewer read it again.":                              true,
		"Tell the same writer what broke.":                                true,
		"Ask the writer, `xp-writer`, to implement the story.":            false,
		"A correction, delegated to a writer and checked by you.":         true,
		"Without subagents, do it yourself.":                              true,
		"Without subagents, do it yourself, as \"Which\nsubagent\" says.": false,
		"Delegate the attack to `xp-reviewer`.":                           false,
		"You are the reviewer of the pair.":                               false,
		"## Which subagent":                                               false,
	} {
		if got := speaksOfAnUnnamedSubagent(paragraph); got != unnamed {
			t.Errorf("speaksOfAnUnnamedSubagent(%q) = %v, want %v", paragraph, got, unnamed)
		}
	}
}

// A paragraph speaks of a subagent when it says the word, hands something to a writer or to a reviewer, or
// addresses one of them with a verb.
var subagentWords = regexp.MustCompile(`(?i)\bsubagents?\b|` +
	`\b(?:to|ask|tell|have|let|give|send|hand|start|resume|spawn|call|get|use) (?:a|an|the|another|the same) (?:new )?(?:writer|reviewer)s?\b`)

func speaksOfAnUnnamedSubagent(paragraph string) bool {
	text := strings.Join(strings.Fields(paragraph), " ")
	return !strings.HasPrefix(text, "#") && subagentWords.MatchString(text) &&
		!strings.Contains(text, "`xp-writer`") && !strings.Contains(text, "`xp-reviewer`") &&
		!strings.Contains(text, `"Which subagent"`)
}

// paragraphs yields each paragraph of the skill, the text between two blank lines, with its file.
func paragraphs(t *testing.T, folder string) func(func(string, string) bool) {
	t.Helper()
	references, err := filepath.Glob(filepath.Join(folder, "references", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return func(yield func(string, string) bool) {
		for _, path := range append([]string{filepath.Join(folder, "SKILL.md")}, references...) {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, _ := filepath.Rel(folder, path)
			for paragraph := range strings.SplitSeq(string(content), "\n\n") {
				if !yield(file, paragraph) {
					return
				}
			}
		}
	}
}
