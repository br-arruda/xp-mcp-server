package main

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	escapes "github.com/charmbracelet/x/ansi"
)

const permalink = "https://example.com/acme/sample/blob/9f2c41d7be0835a6c1d24e7f90ab3358cd71e642/docs/the-day-of-a-branch.md#L12-L40"

func styledIn(t *testing.T, width int, markdown string) string {
	t.Helper()
	shown, err := styled(visible(markdown), width, func() (string, error) { return "", nil })
	if err != nil {
		t.Fatal(err)
	}
	return shown
}

func seenIn(t *testing.T, width int, markdown string) string {
	t.Helper()
	return escapes.Strip(styledIn(t, width, markdown))
}

func TestNothingOfAProseIsLostOrBrokenWhereItWouldNotBeCopiedWhole(t *testing.T) {
	const prose = "## Decisions\n\n" +
		"- [x] The day is the one of the branch: see [the rule](" + permalink + "), and <name> too.\n" +
		"- It was tried in " + permalink + " and kept.\n\n" +
		"1. See [another][one], which has its own address.\n\n" +
		"> A quote that goes on in the next line.\n\n" +
		"```sh\ngrep 'a\\.b' --recursive --include '*.go'  --line-number\n```\n\n" +
		"[one]: https://example.com/one\n"
	const want = `
  ## Decisions

  [✓] The day is the one of the branch:
      see the rule
      ` + permalink + `,
      and <name> too.
  • It was tried in
    ` + permalink + `
    and kept.

  1. See another
     https://example.com/one, which has
     its own address.

  │ A quote that goes on in the next
  │ line.

    grep 'a\.b' --recursive --include '*.go'  --line-number

`
	if got := seenIn(t, 40, prose); got != want {
		t.Errorf("the prose in 40 columns is\n%s\nwant\n%s", got, want)
	}
	if got := styledIn(t, 40, prose); !strings.Contains(got, "\x1b]8;id=") || !strings.Contains(got, ";"+permalink+"\a") {
		t.Errorf("the prose is %q, want its links to be clicked", got)
	}
}

const items = `## Iteration 4: Late books

| NUMBER | TYPE | PRIORITY | STATUS      | ESTIMATE | CREATED    | TITLE                                                                     | NEEDS |
| ------ | ---- | -------- | ----------- | -------- | ---------- | ------------------------------------------------------------------------- | ----- |
| 47 !   | B    | high     | in progress | -        | 2026-11-30 | A reader with \| two cards is charged twice when both are returned at once |       |
| 46     | S    | low      | waiting     | 2        | 2026-11-24 | Titles in other scripts, as 吾輩は猫である, are found by ` + "`sound`" + ` in ação too | 41    |
`

func TestOnlyTheTitleOfATableShrinksAndWhereItDoesNotFitEachRowIsInLines(t *testing.T) {
	for width, want := range map[int]string{
		120: `
  ## Iteration 4: Late books

  NUMBER │ TYPE │ PRIORITY │ STATUS      │ ESTIMATE │ CREATED    │ TITLE                                       │ NEEDS
  ───────┼──────┼──────────┼─────────────┼──────────┼────────────┼─────────────────────────────────────────────┼──────
  47 !   │ B    │ high     │ in progress │ -        │ 2026-11-30 │ A reader with | two cards is charged twice  │
         │      │          │             │          │            │ when both are returned at once              │
  46     │ S    │ low      │ waiting     │ 2        │ 2026-11-24 │ Titles in other scripts, as 吾輩は猫である, │ 41
         │      │          │             │          │            │ are found by  sound  in ação too            │

`,
		80: `
  ## Iteration 4: Late books

  #     T  PRIO  STATUS       EST  CREATED     TITLE                       NEEDS
  ──────────────────────────────────────────────────────────────────────────────
  47 !  B  high  in progress  -    2026-11-30  A reader with | two cards
                                               is charged twice when both
                                               are returned at once
  46    S  low   waiting      2    2026-11-24  Titles in other scripts,    41
                                               as 吾輩は猫である, are
                                               found by  sound  in ação
                                               too

`,
		40: `
  ## Iteration 4: Late books

  NUMBER: 47 !  TYPE: B  PRIORITY: high
    STATUS: in progress
    CREATED: 2026-11-30
    TITLE: A reader with | two cards is
      charged twice when both are
      returned at once

  NUMBER: 46  TYPE: S  PRIORITY: low
    STATUS: waiting  ESTIMATE: 2
    CREATED: 2026-11-24
    TITLE: Titles in other scripts, as
      吾輩は猫である, are found by
       sound  in ação too
    NEEDS: 41

`,
	} {
		if got := seenIn(t, width, items); got != want {
			t.Errorf("the items in %d columns are\n%s\nwant\n%s", width, got, want)
		}
	}
	for _, width := range []int{120, 80, 40} {
		for _, colored := range []string{"\x1b[31mhigh", "\x1b[1;35min progress", "\x1b[1m47 !"} {
			if got := styledIn(t, width, items); !strings.Contains(got, colored) {
				t.Errorf("the items in %d columns are %q, want %q in them", width, got, colored)
			}
		}
	}
}

func TestATableShowsInsaneApartFromHigh(t *testing.T) {
	got := styledIn(t, 80, "| NUMBER | PRIORITY |\n|---|---|\n| 1 | insane |\n| 2 | high |\n")

	for _, colored := range []string{"\x1b[1;31minsane", "\x1b[31mhigh"} {
		if !strings.Contains(got, colored) {
			t.Errorf("the table is %q, want %q in it", got, colored)
		}
	}
}

func TestATableShowsLowestApartFromLow(t *testing.T) {
	got := styledIn(t, 80, "| NUMBER | PRIORITY |\n|---|---|\n| 1 | lowest |\n| 2 | low |\n")

	for _, colored := range []string{"\x1b[3;2mlowest", "\x1b[2mlow\x1b"} {
		if !strings.Contains(got, colored) {
			t.Errorf("the table is %q, want %q in it", got, colored)
		}
	}
}

func TestATableOfAnotherKindShrinksItsWidestColumnsAndKeepsItsAddressesWhole(t *testing.T) {
	const measures = "| Way | Time | Where |\n|---|---|---|\n| An index by the day on which a book is due | 12 ms | %s |\n"
	const want = `
  Way                 │ Time  │ Where
  ────────────────────┼───────┼─────────
  An index by the day │ 12 ms │ on paper
  on which a book is  │       │
  due                 │       │

`
	if got := seenIn(t, 42, fmt.Sprintf(measures, "on paper")); got != want {
		t.Errorf("the table is\n%s\nwant\n%s", got, want)
	}
	if got := styledIn(t, 80, "| Where |\n|---|\n| - https://example.com/one |\n| https://example.com/two |\n"); strings.Count(got, "\x1b]8;id=") != 2 || !strings.Contains(got, "  - ") {
		t.Errorf("the table is %q, want both addresses to be clicked, and the hyphen as it is", got)
	}
	if got := seenIn(t, 80, fmt.Sprintf(measures, "[here]("+permalink+")")); !strings.Contains(got, permalink) || strings.Contains(got, "│") {
		t.Errorf("the table is\n%s\nwant each row in lines, with the address whole", got)
	}
}

func TestACodeInATableIsKeptWholeAndTheTableIsNotWiderThanTheTerminal(t *testing.T) {
	const given = "| Way | What it does |\n|---|---|\n| An index by the day | `slices.SortStableFunc` of them |\n"

	got := seenIn(t, 34, given)

	for line := range strings.SplitSeq(got, "\n") {
		if lipgloss.Width(line) > 34 {
			t.Errorf("the line %q is wider than the terminal", line)
		}
	}
	if !strings.Contains(got, "slices.SortStableFunc") {
		t.Errorf("the table is\n%s\nwant its code whole", got)
	}
}

func TestNoLineIsWiderThanTheTerminalExceptForWhatIsCopiedWhole(t *testing.T) {
	sample := items + "\n- The books that are late, with the reader to call for each one of them.\n\n日本語の文章はスペースがないので、どこで改行するかが問題になります。\n"
	for width := 30; width <= 130; width++ {
		for line := range strings.SplitSeq(seenIn(t, width, sample), "\n") {
			if lipgloss.Width(line) > width {
				t.Errorf("in %d columns there is the line %q", width, line)
			}
		}
	}
}

func TestNothingOfATextReachesTheTerminalAsACommand(t *testing.T) {
	const given = "# Before \x1b]0;taken\a\n\n- \u009b31mred, &#27;[31mred, &#x1B[31mred, &#155;31mred, &rlm;right and `\x1b[2J&#27;[2J`\n" +
		"- [x\x1b[8m](https://example.com/\x1b\\&#x9b;a)\n\n| TITLE |\n|---|\n| a \x1b[31m `&#27;[2J` |\n\n```\n\x1b[2J\n```\n"

	got := styledIn(t, 120, given)

	ours := regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;[^\a\x1b]*\a`)
	if left := ours.ReplaceAllString(got, ""); visible(left) != left {
		t.Errorf("without the style the text is %q, want nothing in it that a terminal obeys", left)
	}
	if seen := escapes.Strip(got); !strings.Contains(seen, "<U+009B>31mred, ␛[31mred, &#x1B[31mred, <U+009B>31mred, <U+200F>right and  ␛[2J&#27;[2J") {
		t.Errorf("what is seen is\n%s\nwant the characters shown", seen)
	}
	for _, link := range regexp.MustCompile(`\x1b\]8;[^\a\x1b]*\a`).FindAllString(got, -1) {
		if inside := strings.Trim(link, "\x1b\a"); visible(inside) != inside {
			t.Errorf("the link %q has what a terminal obeys", link)
		}
	}
}

func TestATextIsSeenAsAMarkdownReaderShowsIt(t *testing.T) {
	const marks = "\\!\\\"\\#\\$\\%\\&\\'\\(\\)\\*\\+\\,\\-\\.\\/\\:\\;\\<\\=\\>\\?\\@\\[\\\\\\]\\^\\_\\`\\{\\|\\}\\~"
	for given, want := range map[string]string{
		"# " + inline("Move ~/.xp to ~/.config/<app>"): "Move ~/.xp to ~/.config/<app>",
		"# " + inline("R&D of <name>, &lt; and \\~"):   "R&D of <name>, &lt; and \\~",
		"- " + marks + ".": "• !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~.",
		"| TITLE |\n|---|\n| " + marks + " `a\\|b \\&lt;` |": "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~  a|b \\&lt;",
		"C:\\dir &copy; &copy 1 &lt;b&gt; &amp;lt; *\\\"a*.": "C:\\dir © &copy 1 <b> &lt; \"a.",
		"In code: `&lt;`, `&#27;[2J` and `\\~`.":             "In code:  &lt; ,  &#27;[2J  and  \\~ .",
		"```\n&lt; &#27; \\~\n```":                           "&lt; &#27; \\~",
		"See [R&D] and [it][R&D].\n\n[R&D]: https://a.org/b": "See R&D https://a.org/b and it https://a.org/b.",
	} {
		if got := seenIn(t, 80, given); !strings.Contains(got, want) {
			t.Errorf("%s\nis seen as\n%s\nwant %q in it", given, got, want)
		}
	}
}

func TestALineThatThePersonBrokeStaysBroken(t *testing.T) {
	const want = `
  One
  two three **
  four

  • Five
    six seven

`
	if got := seenIn(t, 60, "One  \ntwo\nthree \\*\\*\\\nfour\n\n- **Five**  \n  six\n  seven\n"); got != want {
		t.Errorf("the text is\n%s\nwant\n%s", got, want)
	}
}

func TestOnlyAnAddressOfTheWebOrOfTheMailIsClicked(t *testing.T) {
	for address, target := range map[string]string{
		"https://example.com/a b of many words/c": "https://example.com/a%20b%20of%20many%20words/c",
		"HTTP://example.com/a":                    "HTTP://example.com/a",
		"mailto:ana@example.com":                  "mailto:ana@example.com",
		"file:///etc/a file of many words":        "",
		"docs/a file of many words.md":            "",
		"ssh://example.com":                       "",
	} {
		for width := 20; width < 60; width++ {
			got := styledIn(t, width, "A text that says where [it is](<"+address+">) to who reads it.")

			var targets []string
			for _, found := range regexp.MustCompile(`\x1b\]8;([^\a]*)\a`).FindAllStringSubmatch(got, -1) {
				if _, at, _ := strings.Cut(found[1], ";"); at != "" {
					targets = append(targets, at)
				}
			}
			if target == "" && strings.Contains(got, "\x1b]8") || target != "" && (len(targets) == 0 || strings.Trim(strings.Join(targets, "\n"), "\n") != strings.TrimSpace(strings.Repeat(target+"\n", len(targets)))) {
				t.Errorf("in %d columns the targets of %s are %q, want %q", width, address, targets, target)
			}
			if seen := escapes.Strip(got); !strings.Contains(seen, address) {
				t.Errorf("in %d columns the address %s is seen as\n%s\nwant it whole", width, address, seen)
			}
		}
	}
}

func TestEachParagraphOfAnItemOfAListIsApart(t *testing.T) {
	const given = "- First point.\n\n  **More** about it, which goes on in the next line.\n\n  And more.\n\n" +
		"  - Nested.\n\n    More of the nested.\n\n  After the nested.\n\n" +
		"- [x] Met.\n\n  ```\n  code\n  ```\n\n  After the code.\n\n" +
		"> 1. Quoted.\n>\n>    More of the quoted.\n"
	const want = `
  • First point.

    More about it, which goes on
    in the next line.

    And more.
    • Nested.

      More of the nested.
  After the nested.
  [✓] Met.
    code
  After the code.

  │
  │ 1. Quoted.
  │
  │    More of the quoted.

`
	if got := seenIn(t, 34, given); got != want {
		t.Errorf("the list is\n%s\nwant\n%s", got, want)
	}
}

func TestASymbolThatXPUsesForItselfIsShownAsItsCode(t *testing.T) {
	const given = "A \U0001D041 \U0001D07F \U0001D00A &#x1D041; `\U0001D07F` [\U0001D041](https://example.com/\U0001D07F)\n\n" +
		"| TITLE |\n|---|\n| \U0001D041 \\* |\n\n```\n\U0001D07F\n```\n"

	got := seenIn(t, 120, given)

	if visible(got) != got || strings.Count(got, "<U+1D041>") != 4 || strings.Count(got, "<U+1D07F>") != 4 || strings.Count(got, "<U+1D00A>") != 1 {
		t.Errorf("the text is %q, want the code of each symbol", got)
	}
}

func TestATableInAListOrAQuoteIsLaidOutAsTheOthers(t *testing.T) {
	const table = "| Way | Where |\n|---|---|\n| An index | [here](" + permalink + ") |\n"
	given := "- First point.\n\n" + "  " + strings.ReplaceAll(strings.TrimSuffix(table, "\n"), "\n", "\n  ") + "\n\n  After it.\n\n" +
		"> " + strings.ReplaceAll(strings.TrimSuffix(table, "\n"), "\n", "\n> ") + "\n"
	rule := "─────────┼" + strings.Repeat("─", len(" here "+permalink))
	want := `
  • First point.

    Way      │ Where
    ` + rule + `
    An index │ here ` + permalink + `

    After it.

  │ Way      │ Where
  │ ` + rule + `
  │ An index │ here ` + permalink + `

`
	if got := seenIn(t, 200, given); got != want {
		t.Errorf("the tables are\n%s\nwant\n%s", got, want)
	}
	if got := seenIn(t, 200, "- "+strings.ReplaceAll(strings.TrimSuffix(table, "\n"), "\n", "\n  ")+"\n"); !strings.Contains(got, "\n  • Way      │ Where\n    "+rule+"\n    An index │") {
		t.Errorf("the table that starts an item is\n%s\nwant the mark only before its first line", got)
	}
	for line := range strings.SplitSeq(seenIn(t, 40, given), "\n") {
		if strings.Contains(line, "─") && lipgloss.Width(line) > 40 || strings.Contains(line, "[") {
			t.Errorf("in 40 columns there is the line %q", line)
		}
	}
}

const goCode = "- In a list:\n\n  ```go\n  // late answers the loans.\n  func late(at int) string { return \"a\\\\.b &lt;\" }\n  ```\n"

func TestACodeHasTheColorsOfItsLanguageOnlyWhenTheBackgroundIsKnown(t *testing.T) {
	asked := 0
	shown := map[string]string{}
	for _, background := range []string{"", "dark", "light"} {
		got, err := styled(goCode, 40, func() (string, error) { asked++; return background, nil })
		if err != nil {
			t.Fatal(err)
		}
		shown[background] = got
		if seen := escapes.Strip(got); !strings.Contains(seen, "\n    // late answers the loans.\n    func late(at int) string { return \"a\\\\.b &lt;\" }\n") {
			t.Errorf("with the background %q the code is seen as\n%s\nwant it whole and as it was written", background, seen)
		}
	}
	if strings.Contains(shown[""], "\x1b[38;5;") || !strings.Contains(shown["dark"], "\x1b[38;5;") || shown["dark"] == shown["light"] {
		t.Errorf("the code is %q with no background, %q on a dark one and %q on a light one, want colors only with one, and not the same", shown[""], shown["dark"], shown["light"])
	}
	if asked != 3 {
		t.Errorf("the background was asked %d times for 3 texts with code, want once each", asked)
	}
	if _, err := styled("# No code\n\nNone.\n", 40, func() (string, error) { t.Error("the background was asked for a text with no code"); return "", nil }); err != nil {
		t.Fatal(err)
	}
}

func TestTheBackgroundIsForcedThenGivenByTheEnvironmentThenAsked(t *testing.T) {
	for _, one := range []struct {
		style, colorfgbg string
		answer           color.Color
		want             string
	}{
		{"dark", "0;15", color.White, "dark"},
		{"light", "15;0", color.Black, "light"},
		{"none", "15;0", color.Black, ""},
		{"", "15;0", color.White, "dark"},
		{"", "0;default;15", color.Black, "light"},
		{"", "", color.White, "light"},
		{"", "", color.RGBA{0x1e, 0x1e, 0x1e, 0xff}, "dark"},
		{"", "", nil, ""},
	} {
		environment := map[string]string{"XP_STYLE": one.style, "COLORFGBG": one.colorfgbg}
		asked := false
		got, _ := backgroundOf(func(name string) string { return environment[name] }, func() (color.Color, error) {
			asked = true
			if one.answer == nil {
				return nil, errors.New("no answer")
			}
			return one.answer, nil
		})
		if got != one.want || asked != (one.style == "" && one.colorfgbg == "") {
			t.Errorf("with XP_STYLE=%q COLORFGBG=%q and the answer %v the background is %q, asked %v; want %q", one.style, one.colorfgbg, one.answer, got, asked, one.want)
		}
	}
}

func TestATableRightAfterALineOfTextIsApartFromIt(t *testing.T) {
	for given, want := range map[string]string{
		"> Measured:\n> | A | B |\n> |---|---|\n> | 1 | 2 |\n": "  │ Measured:\n  │\n  │ A │ B\n  │ ──┼──\n  │ 1 │ 2\n",
		"- Measured:\n  | A | B |\n  |---|---|\n  | 1 | 2 |\n": "  • Measured:\n\n    A │ B\n    ──┼──\n    1 │ 2\n",
	} {
		if got := seenIn(t, 60, given); !strings.Contains(got, want) {
			t.Errorf("%q is seen as\n%s\nwant\n%s", given, got, want)
		}
	}
}

func TestAnEmptyLineOfACodeHasNoSpaces(t *testing.T) {
	for _, background := range []string{"", "dark"} {
		got, err := styled("```go\na := 1\n\nb := 2\n```\n\n> ```\n> a\n>\n> b\n> ```\n\n- Code:\n\n  ```go\n  a := 1\n\n  b := 2\n  ```\n", 60, func() (string, error) { return background, nil })
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(escapes.Strip(got), "\n") {
			if strings.HasSuffix(line, " ") {
				t.Errorf("with the background %q there is the line %q", background, line)
			}
		}
	}
}

func TestAStyleThatXPDoesNotKnowIsRefusedWithTheOnesItKnows(t *testing.T) {
	_, err := backgroundOf(func(name string) string { return map[string]string{"XP_STYLE": "Dark"}[name] }, noQuestion)
	if err == nil || err.Error() != `XP_STYLE is "Dark"; give dark, light or none` {
		t.Errorf("XP_STYLE=Dark gave the error %v, want it refused with the values it takes", err)
	}
}

func TestTheTagsAreKeptWhenATableIsShortOrInLines(t *testing.T) {
	const tagged = "| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | CREATED | TITLE | NEEDS | TAGS |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 47 | B | high | in progress | - | 2026-11-30 | A reader with two cards is charged twice when both are returned at once | | cli, docs |\n"
	for width, want := range map[int]string{90: "  TAGS\n", 40: "TAGS: cli, docs\n"} {
		if got := seenIn(t, width, tagged); !strings.Contains(got, want) || !strings.Contains(got, "cli, docs") || width == 90 && !strings.Contains(got, "  #  ") {
			t.Errorf("the items in %d columns are\n%s\nwant %q and the tags", width, got, want)
		}
	}
}

func TestTheLineOfASearchShrinksWithTheTitle(t *testing.T) {
	const found = "| NUMBER | TITLE | LINE | NEEDS |\n| --- | --- | --- | --- |\n" +
		"| 47 | A reader with two cards is charged twice when both are returned at once | - [ ] The reader pays only once for the books that were returned on the same day | |\n"
	want := `
  #  │ TITLE                       │ LINE                            │ NEEDS
  ───┼─────────────────────────────┼─────────────────────────────────┼──────
  47 │ A reader with two cards is  │ - [ ] The reader pays only once │
     │ charged twice when both are │ for the books that were         │
     │ returned at once            │ returned on the same day        │
`
	if got := seenIn(t, 80, found); strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Errorf("the items are\n%s\nwant\n%s", got, want)
	}
}
