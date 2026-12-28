package records_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type criterion struct {
	text        string
	isMet       bool
	isOfClient  bool
	validatedOn string
}

func readCriteria(text string) []criterion {
	var all []criterion
	for _, c := range (records.Item{AcceptanceCriteria: text}).Criteria() {
		all = append(all, criterion{c.Text, c.IsMet, c.IsOfClient, c.ValidatedOn})
	}
	return all
}

func TestACriterionIsAnItemOfAListAtTheFirstLevelOfTheSection(t *testing.T) {
	for text, want := range map[string][]criterion{
		"":                     nil,
		"- One.\n- [x] Two.\n": {{text: "One."}, {text: "Two.", isMet: true}},
		"- [ ] One,\n  in two lines.\n\n  More of it.\n  - [ ] Nested.\n  - Nested too.\n- [X] Two.": {{text: "One, in two lines."}, {text: "Two.", isMet: true}},
		"Before:\n\n* [x] One.\n\nBetween.\n\n### More\n\n1. [ ] Two.\n2) [x] Three.\n\nAfter.":      {{text: "One.", isMet: true}, {text: "Two."}, {text: "Three.", isMet: true}},
		"It works\nfor everybody.\n\nAnd always.":                                                    {{text: "It works for everybody."}},
		"[x] It works.\n\nAlways.":                                           {{text: "It works."}},
		"[x] (client, 2026-12-17) It works.":                                 {{"It works.", false, true, "2026-12-17"}},
		"- [] One.\n- [y] Two.\n- [x]Three.\n- [x](a.md) Four.":              {{text: "One."}, {text: "[y] Two."}, {text: "[x]Three."}, {text: "[x](a.md) Four."}},
		"- One.\n-\n- [ ]\n- Two.":                                           {{text: "One."}, {text: "Two."}},
		"> - [ ] Quoted.\n\n```\n- [ ] Code.\n```\n\n- [x] One.":             {{text: "One.", isMet: true}},
		"- [ ] (client) One.\n- (Client) Two.\n- [ ] (client-side) Three.":   {{text: "One.", isOfClient: true}, {text: "Two.", isOfClient: true}, {text: "(client-side) Three."}},
		"- [x] (client, 2026-12-17) One.\n- [x] (client) Two.":               {{"One.", true, true, "2026-12-17"}, {"Two.", true, true, ""}},
		"- [x] (client, 17/12/2026) One.\n- [x] (client, server) They talk.": {{"(client, 17/12/2026) One.", true, true, ""}, {"(client, server) They talk.", true, true, ""}},
		"- [x] **(client)** One.\n- [x] ( Client ) Two.\n- [x] (client , 2026-12-17) Three.": {
			{"**(client)** One.", true, true, ""}, {"( Client ) Two.", true, true, ""}, {"(client , 2026-12-17) Three.", true, true, ""},
		},
		"- [x]\u00a0(client, 2026-12-17) One.": {{"One.", true, true, "2026-12-17"}},
		"- [x] (client, 2026-13-45) One.":      {{"(client, 2026-13-45) One.", true, true, ""}},
		"[ ] One.\n[x] Two,\nlong.":            {{text: "One."}, {text: "Two, long."}},
	} {
		if got := readCriteria(text); !slices.Equal(got, want) {
			t.Errorf("criteria of %q = %+v, want %+v", text, got, want)
		}
	}
}

func TestAMarkChangesOnlyTheCriterionInItsPlaceAndGivesABoxToTheOthersWithout(t *testing.T) {
	const text = "All of:\n\n* One,\n  long.\n  - [ ] Nested.\n* [X] Two.\n* [ ] (client) Three.\n\nAnd:\n\n1. [x] (client, 2026-12-01) Four."
	for _, marked := range []struct {
		met, notMet []int
		want        string
	}{
		{nil, nil, "All of:\n\n* [ ] One,\n  long.\n  - [ ] Nested.\n* [X] Two.\n* [ ] (client) Three.\n\nAnd:\n\n1. [x] (client, 2026-12-01) Four."},
		{[]int{1, 3}, []int{2, 4}, "All of:\n\n* [x] One,\n  long.\n  - [ ] Nested.\n* [ ] Two.\n* [x] (client, 2026-12-17) Three.\n\nAnd:\n\n1. [ ] (client) Four."},
	} {
		if got := records.MarkCriteria(text, marked.met, marked.notMet, "2026-12-17"); got != marked.want {
			t.Errorf("with %v met and %v not, the text is\n%s\nwant\n%s", marked.met, marked.notMet, got, marked.want)
		}
	}
}

func TestACriterionGivenWithNoBoxGetsOneWhenItIsWritten(t *testing.T) {
	project := read(t, sampleTree())
	for given, want := range map[string]string{
		"- One.\n- [x] Two.":                   "- [ ] One.\n- [x] Two.",
		"- [] One.":                            "- [ ] One.",
		"It works.":                            "- [ ] It works.",
		"(client) It works.":                   "- [ ] (client) It works.",
		"[x] It works.":                        "- [x] It works.",
		"[ ] One.\n[x] Two,\nlong.":            "- [ ] One.\n- [x] Two,\n  long.",
		"- [x]\u00a0(client) One.":             "- [x]\u00a0(client) One.",
		"It works\nhere.\n\nAnd there:\n\n> x": "- [ ] It works\n  here.\n\n  And there:\n\n  > x",
		"```\nexit 0\n```":                     "- [ ]\n  ```\n  exit 0\n  ```",
		"1. ```\n   exit 0\n   ```":            "1. [ ]\n   ```\n   exit 0\n   ```",
	} {
		file, err := project.NewStory(records.NewStory{Iteration: 6, Title: "Story", AcceptanceCriteria: given})
		if err != nil || !strings.HasSuffix(string(file.Content), "\n## Acceptance criteria\n\n"+want+"\n") {
			t.Errorf("a story created with %q = %s, %v, want %q", given, file.Content, err, want)
		}
		content := []byte("---\ntitle: Story\nstatus: pending\n---\r\n\r\n## Acceptance criteria\r\n\r\nOld.\r\n")
		changed, err := project.Change(storyPath, content, records.SetSection("acceptance_criteria", given))
		if err != nil || !strings.HasSuffix(strings.ReplaceAll(string(changed), "\r\n", "\n"), "\n## Acceptance criteria\n\n"+want+"\n") {
			t.Errorf("a story changed to %q = %s, %v, want %q", given, changed, err, want)
		}
		if again := records.MarkCriteria(want, nil, nil, ""); again != want {
			t.Errorf("%q written again = %q, want it the same", want, again)
		}
	}
}

func TestAMarkOfTheClientThatIsNotReadAsOneIsRefusedSayingItsForm(t *testing.T) {
	project := read(t, sampleTree())
	for given, form := range map[string]string{
		"- (client, Ana) Two.": "(client, Ana)", "- [ ] **(client)** Two.": "**(client)**", "- [ ] ( client ) Two.": "( client )",
		"- [x] (client, today) Two.": "(client, today)", "- [x] (client , 2026-12-17) Two.": "(client , 2026-12-17)",
	} {
		_, err := project.NewStory(records.NewStory{Iteration: 6, Title: "Story", AcceptanceCriteria: "- One.\n" + given})
		if err == nil || !strings.Contains(err.Error(), "criterion 2 starts with "+strconv.Quote(form)) || !strings.Contains(err.Error(), "(client, 2026-12-17)") {
			t.Errorf("a story created with %q: %v, want the form refused", given, err)
		}
	}
}

func TestATextThatCannotBeTheSectionIsStillRefusedAndNotHiddenInAnItem(t *testing.T) {
	project := read(t, sampleTree())
	for _, given := range []string{"It works.\n\n## Other\n\nText.", "It works.\n\n```\nexit 0"} {
		if _, err := project.NewStory(records.NewStory{Iteration: 6, Title: "Story", AcceptanceCriteria: given}); err == nil {
			t.Errorf("a story created with %q was accepted, want it refused", given)
		}
	}
}

func TestACriterionGetsOneBoxHoweverManyTimesItIsWritten(t *testing.T) {
	for given, want := range map[string]string{
		"        One\nmore":         "- [ ]\n\n          One\n  more",
		"-     One\n      more":     "- [ ] One\n      more",
		"-\n      One\n\n- Two":     "-\n  [ ] One\n\n- [ ] Two",
		"[x]  \n[x] Two\n[ ]\nmore": "- [x] \n- [x] Two\n- [ ] \n  more",
		"1.\n\t1.\n\t  The rest":    "1.\n\t[ ]\n\n    1.\n\t  The rest",
		"--\n-- a":                  "--\n-- a",
		"- [x] One\n-     [ ] Two":  "- [x] One\n-     [ ] Two",
	} {
		written := given
		for range 3 {
			if written = records.MarkCriteria(written, nil, nil, ""); written != want {
				t.Errorf("%q is written as %q, want %q", given, written, want)
				break
			}
		}
	}
}

// checkTheCriteriaStay checks that to write the boxes, or to mark one, changes nothing else of the criteria.
func checkTheCriteriaStay(t *testing.T, given string) {
	t.Helper()
	type criterion struct {
		text, validatedOn string
		isMet, isOfTheirs bool
	}
	read := func(section string) (all []criterion) {
		for _, c := range (records.Item{AcceptanceCriteria: section}).Criteria() {
			all = append(all, criterion{c.Text, c.ValidatedOn, c.IsMet, c.IsOfClient})
		}
		return all
	}
	written := records.MarkCriteria(given, nil, nil, "")
	was, all := read(given), read(written)
	for n := range min(len(was), len(all)) {
		if isMadeAList(given, written) {
			// Outside a list a box counts for nothing until it is written.
			was[n].isMet = all[n].isMet
		}
	}
	if !slices.Equal(was, all) {
		t.Errorf("%q is read as %+v, and as %+v once it is %q", given, was, all, written)
	}
	for n := range all {
		for _, isMet := range []bool{true, false} {
			met, notMet := []int{n + 1}, []int(nil)
			if !isMet {
				met, notMet = notMet, met
			}
			want := slices.Clone(all)
			want[n].isMet = isMet
			if want[n].isOfTheirs {
				want[n].validatedOn = ""
			}
			for _, text := range []string{given, written} {
				marked := records.MarkCriteria(text, met, notMet, "")
				if got := read(marked); !slices.Equal(got, want) {
					t.Errorf("%q with the criterion %d as %v is %q, read as %+v, want %+v", text, n+1, isMet, marked, got, want)
				}
			}
		}
	}
}

func isMadeAList(given, written string) bool {
	first := goldmark.DefaultParser().Parse(text.NewReader([]byte(given))).FirstChild()
	return strings.HasPrefix(written, "- ") && (first == nil || first.Kind() != ast.KindList)
}

func TestToWriteTheBoxesOrToMarkOneChangesNoOtherCriterion(t *testing.T) {
	for given, count := range map[string]int{
		"[ ]\nOne\n[ ]\nTwo": 2, "[x] One\n[ ]\nTwo\n[x] Three": 3, "[ ]\nOne\n[ ]\n(client) Two": 2, "[x]  \n[x] Two": 1, "[ ]\n\nOne\n[x]\n# Two": 2,
		"-     [ ] One\nMore:\n  - [ ] Two": 2, "-     One\nMore:\n  - Two": 2, "- One\n  ===\n- Two": 2, "- [ ]\n  # One": 1, "- <b>\n  One": 1,
		"1.  \t\v\n\tF.\nre": 1, "- \f\n  One": 1, "-  \u00a0\n   One": 1, "-\t  1\n  ": 1, "-\t  1\n  - Two": 1,
	} {
		if all := (records.Item{AcceptanceCriteria: given}).Criteria(); len(all) != count {
			t.Errorf("%q is read as %+v, want %d criteria", given, all, count)
		}
		checkTheCriteriaStay(t, given)
	}
}

func TestACriterionLosesNothingWhateverSpacesAndTabsAreAroundIt(t *testing.T) {
	const text = "The token is refused"
	blanks := []string{""}
	for n := 0; len(blanks[n]) < 5; n++ {
		blanks = append(blanks, blanks[n]+" ", blanks[n]+"\t")
	}
	withNoBlank := func(text string) string {
		return strings.Join(strings.Fields(strings.NewReplacer("[ ]", "", "[x]", "").Replace(text)), "")
	}
	var given []string
	for _, marker := range []string{"-", "*", "+", "1.", "2)", " -", "  *", "   1."} {
		for _, blank := range blanks[1:] {
			given = append(given, marker+blank+text, marker+blank+"[x] "+text, marker+blank+"# "+text, "- One\n"+strings.TrimSpace(marker)+blank+text+"\n"+blank+"\t\t- more")
			given = append(given, marker+"\n"+strings.Repeat(" ", len(marker)+1)+blank+text)
		}
	}
	for _, one := range given {
		checkTheCriteriaStay(t, one)
		all := (records.Item{AcceptanceCriteria: one}).Criteria()
		if len(all) == 0 || !strings.HasPrefix(strings.TrimPrefix(all[len(all)-1].Text, "# "), text) {
			t.Errorf("%q is read as %+v", one, all)
			continue
		}
		written := records.MarkCriteria(one, nil, nil, "")
		met := records.MarkCriteria(written, []int{len(all)}, nil, "")
		for _, now := range []string{written, met} {
			if withNoBlank(now) != withNoBlank(one) || strings.Count(now, "[ ]")+strings.Count(now, "[x]") != len(all) {
				t.Errorf("%q is written as %q", one, now)
			}
			if again := records.MarkCriteria(now, nil, nil, ""); again != now {
				t.Errorf("%q, written again, is %q", now, again)
			}
			if read := (records.Item{AcceptanceCriteria: now}).Criteria(); len(read) != len(all) || read[len(all)-1].Text != all[len(all)-1].Text {
				t.Errorf("%q is read as %+v once it is %q", one, read, now)
			}
		}
	}
}
