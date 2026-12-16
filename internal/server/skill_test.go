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
		// The skill tells of the remote when its text for the records in git is written.
		if _, found := cited[name]; !found && name != "sync_records" {
			t.Errorf("the server registers %q, a tool the skill never cites", name)
		}
	}
}

var (
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	toolName   = regexp.MustCompile(`\b(?:create|read|change|close)_[a-z0-9_]*[a-z0-9]\b`)
)

func citedTools(t *testing.T, folder string) map[string][]string {
	t.Helper()
	references, err := filepath.Glob(filepath.Join(folder, "references", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	cited := map[string][]string{}
	for _, path := range append([]string{filepath.Join(folder, "SKILL.md")}, references...) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		file, _ := filepath.Rel(folder, path)
		for _, code := range inlineCode.FindAllStringSubmatch(string(content), -1) {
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
