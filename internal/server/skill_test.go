package server_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const skillFolder = "../../skills/xp"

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

var (
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	toolName   = regexp.MustCompile(`\b(?:create|read|change|close|sync)_[a-z0-9_]*[a-z0-9]\b`)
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

func TestAParagraphThatDelegatesToTheWriterOrTheReviewerNamesItsAgent(t *testing.T) {
	for file, paragraph := range paragraphs(t, skillFolder) {
		for _, agent := range unnamedAgents(paragraph) {
			t.Errorf("%s delegates without naming %s nor pointing to \"Which subagent\":\n%s", file, agent, paragraph)
		}
	}
}

func TestOnlyADelegationAsksForTheNameOfItsAgent(t *testing.T) {
	cases := []struct {
		paragraph string
		want      []string
	}{
		{"Without a subagent, do it yourself.", nil},
		{"Delegate the attack to a reviewer subagent.", []string{"`xp-revisor`"}},
		{"Delegate the attack to the reviewer, `xp-revisor`. Label it as for the writer.", nil},
		{"Label the delegation as for the writer.", nil},
		{"Do not review code line by line, and delegate.", nil},
		{"Delegating the review is the rule.", []string{"`xp-revisor`"}},
		{"A correction, delegated to a writer and checked by you.", []string{"`xp-escritor`"}},
		{"Delegate it to the writer subagents.", []string{"`xp-escritor`"}},
		{"Delegate it as in \"Who reviews\", in place of \"What the reviewer attacks\".", []string{"`xp-revisor`"}},
		{"Hand the change to the reviewer, as \"Which subagent\" says.", nil},
		{"| delegating and checking | [references/writer.md](references/writer.md) |", nil},
	}
	for _, c := range cases {
		if got := unnamedAgents(c.paragraph); !slices.Equal(got, c.want) {
			t.Errorf("unnamedAgents(%q) = %v, want %v", c.paragraph, got, c.want)
		}
	}
}

var (
	sentence   = regexp.MustCompile(`[.:;!?](?:\s|$)`)
	delegation = regexp.MustCompile(`(?i)\bdelegat(?:e|es|ed|ing)\b|\bhand\w* [a-z ]*to the (?:writer|reviewer)|\b(?:start|resume)\w* a (?:new )?(?:writer|reviewer)`)
	fileName   = regexp.MustCompile(`\[[^\]]*\]\([^)]*\)|[\w/-]+\.md`)
	roles      = []struct {
		words *regexp.Regexp
		agent string
	}{
		{regexp.MustCompile(`(?i)\bwriters?\b|\bthe writing\b`), "`xp-escritor`"},
		{regexp.MustCompile(`(?i)\breviewers?\b|\bthe review\b`), "`xp-revisor`"},
	}
)

// unnamedAgents gives the agents that a paragraph leaves unnamed when one of its sentences
// delegates to the writer or to the reviewer, unless it points to "Which subagent", where
// navigator.md names them.
func unnamedAgents(paragraph string) []string {
	paragraph = strings.Join(strings.Fields(paragraph), " ")
	if strings.HasPrefix(paragraph, "#") || strings.Contains(paragraph, `"Which subagent"`) {
		return nil
	}
	var unnamed []string
	for _, text := range sentence.Split(fileName.ReplaceAllString(paragraph, ""), -1) {
		if !delegation.MatchString(text) {
			continue
		}
		for _, role := range roles {
			if role.words.MatchString(text) && !strings.Contains(paragraph, role.agent) && !slices.Contains(unnamed, role.agent) {
				unnamed = append(unnamed, role.agent)
			}
		}
	}
	return unnamed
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
