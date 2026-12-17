package records_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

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
