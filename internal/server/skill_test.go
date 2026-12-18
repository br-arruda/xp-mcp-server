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

func TestEveryParagraphThatDelegatesToASubagentNamesItsAgent(t *testing.T) {
	agents := map[string]string{"writer": "`xp-escritor`", "reviewer": "`xp-revisor`"}
	subagent := regexp.MustCompile(`\bsubagent\b`)

	for file, paragraph := range paragraphs(t, skillFolder) {
		if strings.HasPrefix(paragraph, "#") || !subagent.MatchString(paragraph) {
			continue
		}
		roles := 0
		for role, agent := range agents {
			if !regexp.MustCompile(`\b` + role + `\b`).MatchString(paragraph) {
				continue
			}
			roles++
			if !strings.Contains(paragraph, agent) {
				t.Errorf("%s speaks of a %s subagent without naming %s:\n%s", file, role, agent, paragraph)
			}
		}
		if roles == 0 && !strings.Contains(paragraph, agents["writer"]) && !strings.Contains(paragraph, agents["reviewer"]) {
			t.Errorf("%s speaks of a subagent without naming its agent:\n%s", file, paragraph)
		}
	}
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
