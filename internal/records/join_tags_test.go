package records_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheTagsThatTwoSidesChangedJoinAsTheAdditionsOfBothWithoutWhatEitherTookOut(t *testing.T) {
	with := func(tags string) string {
		return strings.Replace(whole, "priority: high\n", "priority: high\n"+tags, 1)
	}
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"one added on each side":                  {"tags: [cli]\n", "tags: [cli, docs]\n", "tags: [cli, ux]\n", "tags: [cli, docs, ux]\n"},
		"one taken out and another added":         {"tags: [cli, docs]\n", "tags: [docs]\n", "tags: [cli, docs, ux]\n", "tags: [docs, ux]\n"},
		"the field given on both":                 {"", "tags: [docs]\n", "tags: [ux, Docs]\n", "tags: [docs, ux]\n"},
		"all taken out on one, one more on other": {"tags: [cli]\n", "", "tags: [cli, ux]\n", "tags: [ux]\n"},
		"all taken out on both, in other ways":    {"tags: [cli, ux]\n", "", "tags: []\n", ""},
		"on several lines with a comment":         {"tags: [cli]\n", "tags:\n  - cli\n  - docs # mine\n", "tags: [ux, cli]\n", "tags: [cli, docs, ux]\n"},
		"a comment beside the line":               {"tags: [cli] # why\n", "tags: [cli, docs] # why\n", "tags: [cli, ux]   # mine\n", "tags: [cli, docs, ux] # why\n"},
		"a comment beside the line of the other":  {"tags: [cli]\n", "tags: [cli, docs]\n", "tags: [cli, ux]   # mine\n", "tags: [cli, docs, ux]   # mine\n"},
	} {
		joined, clean, err := records.Join([]byte(with(test.base)), []byte(with(test.ours)), []byte(with(test.theirs)), marked)

		if err != nil || !clean || string(joined) != with(test.want) {
			t.Errorf("%s: Join() = %q, %v, %v, want %q", name, joined, clean, err, with(test.want))
		}
	}
	notWords := with("tags: [cli, two words]\n")
	if _, clean, err := records.Join([]byte(with("tags: [cli]\n")), []byte(notWords), []byte(with("tags: [ux]\n")), marked); err != nil || clean {
		t.Errorf("Join() with what is no word = %v, %v, want both between marks", clean, err)
	}
}

func TestAThemeThatBecameATagOnOneSideStaysWhateverTheOtherChangedInTheTags(t *testing.T) {
	with := func(fields string) string {
		return strings.Replace(whole, "priority: high\n", "priority: high\n"+fields, 1)
	}
	for name, test := range map[string]struct{ base, converted, other, want string }{
		"the tag that repeats the theme taken out": {"theme: CLI\ntags: [cli, docs]\n", "tags: [cli, docs]\n", "theme: CLI\ntags: [docs]\n", "tags: [docs, cli]\n"},
		"all the tags taken out":                   {"theme: CLI\ntags: [cli]\n", "tags: [cli]\n", "theme: CLI\n", "tags: [cli]\n"},
		"a tag added on each side":                 {"theme: CLI\ntags: [docs]\n", "tags: [docs, cli, ux]\n", "theme: CLI\ntags: [docs, api]\n", "tags: [docs, cli, ux, api]\n"},
		"another theme given":                      {"theme: CLI\ntags: [docs]\n", "tags: [docs, cli]\n", "theme: UX\ntags: [docs]\n", "tags: [docs, ux]\n"},
	} {
		for side, texts := range map[string][2]string{"here": {test.converted, test.other}, "there": {test.other, test.converted}} {
			joined, clean, err := records.Join([]byte(with(test.base)), []byte(with(texts[0])), []byte(with(texts[1])), marked)

			held := records.Project{}.ItemWith(records.Item{Path: "sample/it01/S001.md"}, joined)
			want := records.Project{}.ItemWith(records.Item{Path: "sample/it01/S001.md"}, []byte(with(test.want)))
			slices.Sort(held.Tags)
			slices.Sort(want.Tags)
			if err != nil || !clean || held.Theme != "" || !slices.Equal(held.Tags, want.Tags) {
				t.Errorf("%s, converted %s: Join() = %q, %v, %v, want the tags %v and no theme", name, side, joined, clean, err, want.Tags)
			}
		}
	}
}

func TestAThemeThatNoSideMadeATagStaysATheme(t *testing.T) {
	with := func(fields string) string {
		return strings.Replace(whole, "priority: high\n", "priority: high\n"+fields, 1)
	}

	joined, clean, err := records.Join([]byte(with("theme: CLI\ntags: [docs]\n")), []byte(with("theme: CLI\ntags: [docs, ux]\n")), []byte(with("theme: CLI\n")), marked)

	if want := with("theme: CLI\ntags: [ux]\n"); err != nil || !clean || string(joined) != want {
		t.Errorf("Join() = %q, %v, %v, want %q", joined, clean, err, want)
	}
}
