package main

import (
	"strings"
	"testing"
)

func TestATextOfOneLineKeepsItsCodeAndItsLinksAndShowsTheRestAsItWasTyped(t *testing.T) {
	for given, want := range map[string]string{
		"Sign in":                              "Sign in",
		"# 3: snake_case, 2 * 3 and A & B":     "# 3: snake_case, 2 * 3 and A & B",
		"See `xp list <type>` at https://a.io": "See `xp list <type>` at https://a.io",
		"Print *.go, and *all*":                `Print \*.go, and \*all\*`,
		"Use `xp` on <label>":                  "Use \\`xp\\` on \\<label>",
		"A &lt; and [x](y)":                    `A \&lt; and \[x](y)`,
		`A \* star`:                            `A \\\* star`,
		"One\nTwo\x1b[31m":                     "One␊Two␛[31m",
	} {
		if got := inline(given); got != want {
			t.Errorf("inline(%q) = %q, want %q", given, got, want)
		}
	}
}

func TestATableIsAlignedAndNoCellBreaksIt(t *testing.T) {
	var out strings.Builder
	printed := printer{w: &out}

	printed.table([]string{"NUMBER", "TITLE"}, [][]string{{"1", "One | two"}, {"12", "日本"}, {"3", ""}})

	want := "\n" +
		"| NUMBER | TITLE      |\n" +
		"| ------ | ---------- |\n" +
		"| 1      | One \\| two |\n" +
		"| 12     | 日本       |\n" +
		"| 3      |            |\n"
	if out.String() != want || printed.err != nil {
		t.Errorf("the table is\n%s(%v)\nwant\n%s", out.String(), printed.err, want)
	}
}
