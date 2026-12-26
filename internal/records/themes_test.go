package records_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func storyOf(fields string) string {
	return strings.Replace(storyFile, "theme: uploads\norigin: K074\n", "origin: K074\n"+fields, 1)
}

func treeWith(fields string) fstest.MapFS {
	tree := sampleTree()
	tree["sample/it06/S066.md"] = &fstest.MapFile{Data: []byte(storyOf(fields))}
	return tree
}

func TestAThemeTakesTheFormOfATag(t *testing.T) {
	for theme, want := range map[string]string{
		"CLI": "cli", "Access Control": "access-control", "docs, site": "docs-site", "UI / UX": "ui-ux", "v1.2": "v1.2", "a_b/c": "a_b/c",
		"(Sign in)": "sign-in", "Ação": "ação", "C++": "c", "?!": "",
	} {
		if got := records.TagOfTheme(theme); got != want {
			t.Errorf("TagOfTheme(%q) = %q, want %q", theme, got, want)
		}
	}
}

func TestAThemeIsReadAsOneMoreTag(t *testing.T) {
	for fields, want := range map[string][]string{
		"theme: Access Control\n":               {"access-control"},
		"theme: CLI\ntags: [docs]\n":            {"docs", "cli"},
		"theme: CLI\ntags: [cli, docs]\n":       {"cli", "docs"},
		"theme: \"?\"\ntags: [docs]\n":          {"docs"},
		"tags: [docs]\n":                        {"docs"},
		"theme: a # b\ntags: [docs]\n":          {"docs"},
		"theme: CLI\ntags: [two words, docs]\n": {"docs", "cli"},
	} {
		if got := read(t, treeWith(fields)).Iterations[0].Items[0].Tags; !reflect.DeepEqual(got, want) {
			t.Errorf("with %q the tags = %q, want %q", fields, got, want)
		}
	}
}

func TestTheThemeOfAFileGoesToItsTagsAndNothingElseChanges(t *testing.T) {
	for fields, want := range map[string]string{
		"theme: Access Control\n":                 "tags: [access-control]\n",
		"theme: CLI\ntags: [docs] # mine\n":       "tags: [docs, cli] # mine\n",
		"tags:\n  - docs\ntheme: docs\n":          "tags: [docs]\n",
		"theme: >-\n  Uploads\n  and downloads\n": "tags: [uploads-and-downloads]\n",
		"theme: \"?\"\n":                          "theme: \"?\"\n",
		"theme: a # b\n":                          "theme: a # b\n",
		"theme: CLI\ntags: [two words]\n":         "theme: CLI\ntags: [two words]\n",
		"tags: [docs]\n":                          "tags: [docs]\n",
	} {
		got, err := read(t, sampleTree()).ThemeAsTag("sample/it06/S066.md", []byte(storyOf(fields)))
		if err != nil || string(got) != storyOf(want) {
			t.Errorf("with %q the file is\n%s\n(%v), want\n%s", fields, got, err, storyOf(want))
		}
	}
}

func TestTheNamesOfTheFieldsLeaveTheThemeOut(t *testing.T) {
	for _, problem := range read(t, treeWith("them: CLI\n")).Problems {
		if strings.Contains(problem.Text, "the names are") && !strings.Contains(problem.Text, "theme") {
			return
		}
	}
	t.Error("want the names of the fields, without theme, in the problem of a field that does not exist")
}
