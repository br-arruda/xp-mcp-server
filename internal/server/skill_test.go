package server_test

import (
	"os"
	"strings"
	"testing"
)

func TestTheSkillThatGoesWithTheServerIsNamedXpAndDescribed(t *testing.T) {
	content, err := os.ReadFile("../../skills/xp/SKILL.md")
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
