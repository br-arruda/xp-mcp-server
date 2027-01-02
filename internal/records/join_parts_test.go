package records_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// It stands for git: it joins nothing that both changed, and shows the two between marks.
func marked(_, ours, theirs string) (string, bool, error) {
	return "<\n" + ours + "=\n" + theirs + ">\n", false, nil
}

const whole = `---
# of the person
origin: a
status: pending # why
priority: high
updated_at: 2026-01-01
---
# it

## Acceptance criteria

first

## Notes

old
`

func TestTwoVersionsOfARecordJoinByFieldAndBySection(t *testing.T) {
	with := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(whole) }
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"fields beside each other": {
			ours: with("pending", "in_progress"), theirs: with("priority: high", "priority: low"), want: with("pending", "in_progress", "priority: high", "priority: low"),
		},
		"the same change on both":  {ours: with("origin: a", "origin: b"), theirs: with("origin: a", "origin: b", "old", "new"), want: with("origin: a", "origin: b", "old", "new")},
		"the later of the changes": {ours: with("-01\n", "-03\n", "old", "new"), theirs: with("-01\n", "-02\n", "first", "1st"), want: with("-01\n", "-03\n", "old", "new", "first", "1st")},
		"a field of one side, and one taken out of the other": {
			ours: with("priority: high\n", ""), theirs: with("priority: high\n", "priority: high\n# mine\ncolor: red\n"), want: with("priority: high\n", "# mine\ncolor: red\n"),
		},
		"a field more on each side": {
			ours: with("origin: a\n", "origin: a\nx: 1\n"), theirs: with("origin: a\n", "origin: a\ny: 1\n"), want: with("origin: a\n", "origin: a\ny: 1\nx: 1\n"),
		},
		"a comment and its field": {ours: with("# of the person", "# of a person"), theirs: with("origin: a", "origin: b"), want: with("# of the person", "# of a person", "origin: a", "origin: b")},
		"another order and another value": {
			ours: with("origin: a\nstatus: pending # why\n", "status: pending # why\norigin: a\n"), theirs: with("origin: a", "origin: b"),
			want: with("origin: a\nstatus: pending # why\n", "status: pending # why\norigin: b\n"),
		},
		"another value and another order": {
			ours: with("origin: a", "origin: b"), theirs: with("origin: a\nstatus: pending # why\n", "status: pending # why\norigin: a\n"),
			want: with("origin: a\nstatus: pending # why\n", "status: pending # why\norigin: b\n"),
		},
		"the title and the text below it": {
			ours: with("# it\n", "# that\n"), theirs: with("# it\n", "# it\nSome text.\n"), want: with("# it\n", "# that\nSome text.\n"),
		},
		"the last section and one after it": {
			ours: with("old", "new"), theirs: whole + "\n## Result\n\ngood\n", want: with("old", "new") + "\n## Result\n\ngood\n",
		},
		"the line ends of one side": {ours: with("\n", "\r\n"), theirs: with("origin: a", "origin: b"), want: with("origin: a", "origin: b", "\n", "\r\n")},
		"the line ends of the other, and no end of the last line": {
			ours: with("origin: a", "origin: b"), theirs: strings.TrimSuffix(with("\n", "\r\n"), "\r\n"), want: strings.TrimSuffix(with("origin: a", "origin: b", "\n", "\r\n"), "\r\n"),
		},
		"the last line has no end, and the other side writes more": {
			base: strings.TrimSuffix(whole, "\n"), ours: strings.TrimSuffix(with("old", "new"), "\n"), theirs: whole + "\n## Result\n\ngood\n",
			want: with("old", "new") + "\n## Result\n\ngood\n",
		},
		"a group of the settings": {
			base: "---\nlanguage:\n  records: en\n  # why\n  code: en\n---\n", ours: "---\nlanguage:\n  records: pt\n  # why\n  code: en\n---\n",
			theirs: "---\nlanguage:\n  records: en\n  # why\n  code: fr\n  talk: fr\n---\n", want: "---\nlanguage:\n  records: pt\n  # why\n  code: fr\n  talk: fr\n---\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			base := test.base
			if base == "" {
				base = whole
			}

			got, clean, err := records.Join([]byte(base), []byte(test.ours), []byte(test.theirs), marked)

			if err != nil || !clean || string(got) != test.want {
				t.Errorf("Join() = %v, %v\n%q\nwant\n%q", clean, err, got, test.want)
			}
		})
	}
}

func TestOnlyWhatBothChangedIsShownAsAConflict(t *testing.T) {
	with := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(whole) }
	for name, test := range map[string]struct{ ours, theirs, want string }{
		"a field": {
			ours: with("origin: a", "origin: b", "pending", "done"), theirs: with("origin: a", "origin: c", "old", "new"),
			want: with("origin: a", "<\norigin: b\n=\norigin: c\n>", "pending", "done", "old", "new"),
		},
		"the title": {
			ours: with("# it", "# that"), theirs: with("# it", "# this"), want: with("# it\n", "<\n# that\n=\n# this\n>\n"),
		},
		"the text of a section": {
			ours: with("old", "mine"), theirs: with("old", "theirs", "first", "1st"),
			want: with("\n## Notes\n\nold", "<\n\n## Notes\n\nmine\n=\n\n## Notes\n\ntheirs\n>", "first", "1st"),
		},
		"a field that one took out": {
			ours: with("priority: high\n", ""), theirs: with("priority: high", "priority: low"), want: with("priority: high\n", "<\n=\npriority: low\n>\n"),
		},
	} {
		got, clean, err := records.Join([]byte(whole), []byte(test.ours), []byte(test.theirs), marked)

		if err != nil || clean || string(got) != test.want {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, got, test.want)
		}
	}
}

func TestWhatIsNotARecordOnBothSidesIsJoinedByItsLines(t *testing.T) {
	for name, pair := range map[string][2]string{
		"no fields":                          {"text\n", "other\n"},
		"a field twice":                      {"---\na: 1\na: 2\n---\n", "---\na: 1\n---\n"},
		"a section that comes twice":         {"---\n---\n## A\n\nx\n\n## A\n\ny\n", "---\n---\n## A\n\nz\n"},
		"a code fence that takes in the end": {"---\n---\n## A\n\n```\n\n## B\n", "---\n---\n## A\n\nz\n"},
	} {
		got, clean, err := records.Join(nil, []byte(pair[0]), []byte(pair[1]), func(_, ours, theirs string) (string, bool, error) {
			return ours + "|" + theirs, false, nil
		})

		if _, theirs, _ := strings.Cut(string(got), "|"); err != nil || clean || theirs == "" || !strings.HasSuffix(pair[1], theirs) {
			t.Errorf("%s: Join() = %q, %v, %v", name, got, clean, err)
		}
	}
}

// The lines would join it, as they would join what one side removed and the other changed.
func TestWhatTheLinesWouldJoinIsStillAConflict(t *testing.T) {
	const text = "\n\n## Notes\n\nold\n"
	renamed, changed := strings.Replace(whole, "## Notes", "## Remarks", 1), strings.Replace(whole, "old", "new", 1)

	got, clean, err := records.Join([]byte(whole), []byte(renamed), []byte(changed), marked)

	want := strings.Replace(whole, text[1:], "<\n=\n"+strings.Replace(text[1:], "old", "new", 1)+">\n"+strings.Replace(text[1:], "Notes", "Remarks", 1), 1)
	if err != nil || clean || string(got) != want {
		t.Errorf("Join() = %v, %v\n%s\nwant\n%s", clean, err, got, want)
	}
}

func TestAnItemConcludedOnOneSideAndMovedOnTheOtherIsAConflict(t *testing.T) {
	in := func(iteration, status string) string {
		return strings.NewReplacer("origin: a\n", "origin: a\n"+iteration, "status: pending # why\n", status).Replace(whole)
	}
	const first, second, pending, done = "iteration: 1\n", "iteration: 2\n", "status: pending\n", "status: done\nclosed_at: 2026-01-01\n"
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"concluded here, moved there":            {in(first, pending), in(first, done), in(second, pending), in("<\n"+first+"=\n"+second+">\n", done)},
		"moved here, concluded there":            {in(first, pending), in(second, pending), in(first, done), in("<\n"+second+"=\n"+first+">\n", done)},
		"concluded here, unplanned there":        {in(first, pending), in(first, done), in("", pending), in("<\n"+first+"=\n>\n", done)},
		"planned here, discarded in the backlog": {in("", pending), in(first, pending), in("", done), in("<\n"+first+"=\n>\n", done)},
	} {
		got, clean, err := records.Join([]byte(test.base), []byte(test.ours), []byte(test.theirs), marked)

		if err != nil || clean || string(got) != test.want {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant the conflict\n%s", name, clean, err, got, test.want)
		}
	}

	both := in(second, done)
	got, clean, err := records.Join([]byte(in(first, pending)), []byte(both), []byte(strings.Replace(in(first, pending), "old", "new", 1)), marked)
	if want := strings.Replace(both, "old", "new", 1); err != nil || !clean || string(got) != want {
		t.Errorf("moved and concluded on one side: Join() = %v, %v\n%s\nwant\n%s", clean, err, got, want)
	}
}

func TestATextWhoseSectionsCannotBeToldIsOne(t *testing.T) {
	ours, theirs := strings.Replace(whole, "first\n", "first\n```\n", 1), strings.Replace(whole, "old", "new", 1)
	fields, _, _ := strings.Cut(whole, "---\n# it")
	fields += "---\n"

	got, clean, err := records.Join([]byte(whole), []byte(ours), []byte(theirs), marked)

	want := fields + "<\n" + strings.TrimPrefix(ours, fields) + "=\n" + strings.TrimPrefix(theirs, fields) + ">\n"
	if err != nil || clean || string(got) != want {
		t.Errorf("Join() = %v, %v\n%s\nwant\n%s", clean, err, got, want)
	}
}

func TestOnlyTheTextOfASectionGoesToTheLinesWithWhatItWas(t *testing.T) {
	base := strings.Replace(whole, "origin: a", "origin: |\n  a\n  b\n  c", 1)
	ours, theirs := strings.NewReplacer("  a", "  1", "old", "mine").Replace(base), strings.NewReplacer("  c", "  3", "old", "theirs").Replace(base)
	var bases []string

	_, _, err := records.Join([]byte(base), []byte(ours), []byte(theirs), func(base, _, _ string) (string, bool, error) {
		bases = append(bases, base)
		return "", false, nil
	})

	if want := []string{"", "\n## Notes\n\nold\n"}; err != nil || !slices.Equal(bases, want) {
		t.Errorf("the lines were joined from %q (%v), want %q", bases, err, want)
	}
}

func TestLineEndsOfTwoKindsInOneFileStayEachAsItIs(t *testing.T) {
	mixed := strings.Replace(whole, "first\n", "first\r\n", 1)

	got, clean, err := records.Join([]byte(mixed), []byte(strings.Replace(mixed, "old", "new", 1)), []byte(strings.Replace(mixed, "origin: a", "origin: b", 1)), marked)

	if want := strings.NewReplacer("old", "new", "origin: a", "origin: b").Replace(mixed); err != nil || !clean || string(got) != want {
		t.Errorf("Join() = %v, %v, %q, want %q", clean, err, got, want)
	}
}

func TestTheLastLineEndThatASideTookOutOfAFileOfTwoKindsGoesWholeAndAReturnOfTheTextStays(t *testing.T) {
	const result = "\r\n## Result\r\n\r\ngood"
	mixed := strings.Replace(whole, "old\n", "old\r\n", 1)
	noEnd, onlyReturn := strings.TrimSuffix(mixed, "\r\n"), strings.TrimSuffix(mixed, "\n")
	noNotes, _, _ := strings.Cut(whole, "\n\n## Notes")
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"a side took out the line end":                      {mixed, mixed + result + "\r\n", noEnd, noEnd + "\n" + result},
		"a side took out only its \\n":                      {mixed, onlyReturn, mixed + result + "\r\n", onlyReturn + "\r\n" + result},
		"the side with the last line ends it in a lone \\r": {onlyReturn, mixed + result + "\r", noNotes, noNotes + "\n" + result + "\r"},
	} {
		got, clean, err := records.Join([]byte(test.base), []byte(test.ours), []byte(test.theirs), marked)

		if err != nil || !clean || string(got) != test.want {
			t.Errorf("%s: Join() = %v, %v, %q, want %q", name, clean, err, got, test.want)
		}
	}
}

func TestALoneReturnThatEndsTheFileOfASideIsInTheJoinOnlyAsTheTextOfItsSection(t *testing.T) {
	const head, result = "---\norigin: a\n---\n\n## Notes\n\n", "\n## Result\n\ngood\n"
	windows := strings.NewReplacer("\n", "\r\n")
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"the last line of the other side is the same, and ends in \\r\\n": {
			head + "good\r\n", head + "good\r", head + "good\r\n" + result[:len(result)-1] + "\r\n", head + "good\r\r\n" + strings.TrimSuffix(result, "\n"),
		},
		"the other side writes a section after it": {
			head + "old\n", head + "new\r", head + "old\n" + result, head + "new\r\r\n" + strings.TrimSuffix(result, "\n"),
		},
		"the other side writes a section after it, in \\r\\n": {
			windows.Replace(head + "old\n"), windows.Replace(head) + "new\r", windows.Replace(head + "old\n" + result), windows.Replace(head) + "new\r\r\n" + strings.TrimSuffix(windows.Replace(result), "\r\n"),
		},
		"the text of one side has it before a \\r\\n, and the other side ends its lines in \\n": {
			windows.Replace(head + "old\n" + result), windows.Replace(head + "new\r\n" + result), head + "old\n" + result, head + "new\r\r\n" + result,
		},
	} {
		for _, sides := range [][2]string{{test.ours, test.theirs}, {test.theirs, test.ours}} {
			got, clean, err := records.Join([]byte(test.base), []byte(sides[0]), []byte(sides[1]), marked)

			if err != nil || !clean || string(got) != test.want {
				t.Errorf("%s: Join() = %v, %v, %q, want %q", name, clean, err, got, test.want)
			}
		}
	}
}

// pieces are the fields and the sections of a record, by their names, in the order that they come.
type pieces struct {
	names []string
	texts map[string]string
}

func (p pieces) text() string {
	fields, sections := "", ""
	for _, name := range p.names {
		if strings.HasPrefix(name, "#") {
			sections += "\n" + name + "\n\n" + p.texts[name] + "\n"
		} else {
			fields += name + ": " + p.texts[name] + "\n"
		}
	}
	return "---\n" + fields + "---\n" + sections
}

func (p pieces) changed(random *rand.Rand) pieces {
	after := pieces{texts: map[string]string{}}
	for _, name := range p.names {
		text := p.texts[name]
		switch random.IntN(6) {
		case 0:
			continue
		case 1, 2:
			text = fmt.Sprint("v", random.IntN(3))
		}
		after.names, after.texts[name] = append(after.names, name), text
	}
	for _, name := range []string{"a", "b", "c", "d", "## A", "## B", "## C", "## D"} {
		if p.texts[name] == "" && random.IntN(3) == 0 {
			after.names = slices.Insert(after.names, random.IntN(len(after.names)+1), name)
			after.texts[name] = fmt.Sprint("v", random.IntN(3))
		}
	}
	if random.IntN(3) == 0 {
		random.Shuffle(len(after.names), func(i, j int) { after.names[i], after.names[j] = after.names[j], after.names[i] })
	}
	return after
}

// The rule, told without the order of the lines: what one side left as it was is as the other side has it,
// and what each made another thing is a conflict.
func byTheRule(base, ours, theirs pieces) (taken, conflicts []string) {
	for _, name := range []string{"## A", "## B", "## C", "## D", "a", "b", "c", "d"} {
		was, our, their := base.texts[name], ours.texts[name], theirs.texts[name]
		text := our
		if our == was {
			text = their
		}
		if our != was && their != was && our != their {
			conflicts = append(conflicts, name+" "+our+" or "+name+" "+their)
		} else if text != "" {
			taken = append(taken, name+" "+text)
		}
	}
	return taken, conflicts
}

var (
	conflictInText = regexp.MustCompile(`(?s)<\n(.*?)=\n(.*?)>\n`)
	pieceInText    = regexp.MustCompile(`(?m)^(?:([a-d]): (.*)|(## [A-D])\n\n(.*))\n`)
)

func piecesIn(text string) (found []string) {
	for _, match := range pieceInText.FindAllStringSubmatch(text, -1) {
		found = append(found, match[1]+match[3]+" "+match[2]+match[4])
	}
	slices.Sort(found)
	return found
}

func conflictsIn(text string) (found []string) {
	for _, match := range conflictInText.FindAllStringSubmatch(text, -1) {
		ours, theirs := strings.Join(piecesIn(match[1]), ", "), strings.Join(piecesIn(match[2]), ", ")
		if ours == "" {
			ours = theirs[:strings.LastIndex(theirs, " ")+1]
		} else if theirs == "" {
			theirs = ours[:strings.LastIndex(ours, " ")+1]
		}
		found = append(found, ours+" or "+theirs)
	}
	slices.Sort(found)
	return found
}

func TestAJoinAtRandomFollowsTheRule(t *testing.T) {
	rounds := 2000
	if asked, err := strconv.Atoi(os.Getenv("RECORDS_TEST_ROUNDS")); err == nil {
		rounds = asked
	}
	random := rand.New(rand.NewPCG(1, 0))
	for round := range rounds {
		base := pieces{}.changed(random)
		ours, theirs := base.changed(random), base.changed(random)
		taken, conflicts := byTheRule(base, ours, theirs)

		got, clean, err := records.Join([]byte(base.text()), []byte(ours.text()), []byte(theirs.text()), marked)

		isRight := slices.Equal(piecesIn(conflictInText.ReplaceAllString(string(got), "")), taken) && slices.Equal(conflictsIn(string(got)), conflicts)
		if err != nil || clean != (len(conflicts) == 0) || !isRight {
			t.Fatalf("round %d: from\n%s\nours\n%s\ntheirs\n%s\nJoin() = %v, %v\n%s\nwant %q and the conflicts %q",
				round, base.text(), ours.text(), theirs.text(), clean, err, got, taken, conflicts)
		}
	}
}
