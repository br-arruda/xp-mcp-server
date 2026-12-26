package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	pending = "status: pending\n"
	mine    = "started_at: 2026-12-16T09:00:00.000Z\nstarted_on: laptop\nstarted_by: ana\n"
	other   = "started_at: 2026-12-16T10:00:00.000Z\nstarted_on: desk\n"
	older   = "started_at: 2026-12-01T10:00:00.000Z\nstarted_on: tower\nstarted_by: rui\n"
	held    = "agent: writer\nworktree: feature-a\nbranch: feat/a\n"
	heldToo = "agent: another\nbranch: feat/b\n"
	going   = "status: in_progress\n"
	closed  = "status: done\nclosed_at: 2026-12-17\n"
)

func item(title, fields, text string) []byte {
	return []byte("---\ntitle: " + title + "\n" + fields + "---\n\n## Acceptance criteria\n\n" + text + "\n")
}

func TestOfTwoStartsTheOneOfTheOtherHostStaysWithWhatEachDidBesidesIt(t *testing.T) {
	there := records.Start{At: "2026-12-16T10:00:00.000Z", On: "desk"}
	for name, test := range map[string]struct {
		base, ours, theirs, want string
		lost                     bool
	}{
		"both started what was pending":            {pending, going + mine, going + other, going + other, true},
		"both took it over":                        {going + older, going + mine, going + other, going + other, true},
		"here it was also concluded":               {pending, closed + mine, going + other, closed + other, true},
		"there it was also concluded":              {pending, going + mine, closed + other, closed + other, true},
		"here it was put in progress by hand":      {pending, going, going + other, going + other, true},
		"there it was put in progress by hand":     {pending, going + mine, going, going + mine, false},
		"there it went back to pending":            {pending, going + mine, pending, going + mine, false},
		"here it was already back to pending":      {going + older, pending, going + older, pending, false},
		"only the other took it over":              {going + older, going + older, going + other, going + other, false},
		"only this one took it over":               {going + other, going + mine, going + other, going + mine, false},
		"both said who has it":                     {pending, going + mine + held, going + other + heldToo, going + other + heldToo, true},
		"only this one said who has it":            {pending, going + mine + held, going + other, going + other, true},
		"concluded here, and held there":           {pending, closed + mine, going + other + held, closed + other, true},
		"the other started and this one concluded": {going + other, closed + other, going + other, closed + other, false},
	} {
		base, ours, theirs := item("a", test.base, "first"), item("b", test.ours, "first"), item("a", test.theirs, "second")

		joined, clean, err := records.Join(base, ours, theirs, marked)
		start, lost := records.LostStart(base, ours, theirs)

		if want := string(item("b", test.want, "second")); err != nil || !clean || !sameFields(string(joined), want) {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, joined, want)
		}
		if lost != test.lost || lost && start.Start != there {
			t.Errorf("%s: LostStart() = %+v, %v, want %v", name, start, lost, test.lost)
		}
	}
}

// The order in which the fields come is not what is told here.
func sameFields(a, b string) bool {
	for line := range strings.Lines(a + b) {
		if strings.Count(a, line) != strings.Count(b, line) {
			return false
		}
	}
	return true
}

func TestTheStatusGoesWithTheDatesAndTheNamesThatComeWithIt(t *testing.T) {
	gone := "status: deleted\n" + older
	discarded := "status: discarded\nclosed_at: 2026-12-18\n"
	for name, test := range map[string]struct {
		base, ours, theirs, want string
		lost                     string
	}{
		"back to pending there and taken over here":     {going + older, going + mine, pending, going + mine, ""},
		"started here and concluded there":              {pending, going + mine, closed, closed, "done"},
		"started here and discarded there":              {pending, going + mine, discarded, discarded, "discarded"},
		"started here and deleted there":                {pending, going + mine, "status: deleted\n", "status: deleted\n", "deleted"},
		"taken over here and concluded there":           {going + older, going + mine, closed + older, closed + older, "done"},
		"taken over here and deleted there":             {going + older, going + mine, gone, gone, "deleted"},
		"held there and concluded here":                 {going + older + held, closed + older, going + older + held, closed + older, ""},
		"back to pending here and nothing there":        {going + older, pending, going + older, pending, ""},
		"concluded there and nothing here":              {going + older, going + older, closed + older, closed + older, ""},
		"the same on both":                              {pending, closed, closed, closed, ""},
		"concluded here and back to pending there":      {going + older, closed + older, pending, closed + older, ""},
		"back to pending here and concluded there":      {going + older, pending, closed + older, closed + older, "done"},
		"concluded here and taken over there":           {going + older, closed + older, going + other, closed + older, ""},
		"back to pending here and taken over there":     {going + older, pending, going + other, going + other, ""},
		"concluded here and started there":              {pending, closed, going + other, closed, ""},
		"concluded at another time":                     {pending, closed, "status: done\nclosed_at: 2026-12-18\n", "status: done\nclosed_at: 2026-12-18\n", ""},
		"done here and discarded there":                 {going + older, closed + older, discarded + older, "", ""},
		"each started and concluded it":                 {pending, closed + mine, closed + other, closed + other, "done"},
		"deleted here and taken over there":             {going + older, gone, going + other, "", ""},
		"opened again by hand here and discarded there": {closed, pending, discarded, "", ""},
		"each concluded in its way what it started":     {pending, closed + mine, discarded + other, "", "discarded"},
		"started and concluded here, discarded there":   {pending, closed + mine, discarded, "", ""},
	} {
		base, ours, theirs := item("a", test.base, "first"), item("b", test.ours, "first"), item("a", test.theirs, "second")

		joined, clean, err := records.Join(base, ours, theirs, marked)
		lost, isLost := records.LostStart(base, ours, theirs)

		want := string(item("b", test.want, "second"))
		if test.want == "" {
			want = string(item("b", "<\n"+test.ours+"=\n"+test.theirs+">\n", "second"))
		}
		if err != nil || clean != (test.want != "") || !sameFields(string(joined), want) {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, joined, want)
		}
		if isLost != (test.lost != "") || isLost && (lost.Became != test.lost || lost.Here) {
			t.Errorf("%s: LostStart() = %+v, %v, want it to have become %q", name, lost, isLost, test.lost)
		}
	}
}

func TestWhatBothSidesEndedInTheSameWayLosesNoReason(t *testing.T) {
	ended := func(status, at, more string) string { return "status: " + status + "\n" + at + more }
	const first, last = "closed_at: 2026-12-17\n", "closed_at: 2026-12-18\n"
	const mine, other = "discard_reason: mine\n", "discard_reason: theirs\n"
	const deletedFirst, deletedLast = "status_before_deletion: pending\ndeleted_at: 2026-12-17\n", "status_before_deletion: in_progress\ndeleted_at: 2026-12-18\n"
	for name, test := range map[string]struct {
		ours, theirs, want string
		clean              bool
	}{
		"discarded for two reasons":        {ended("discarded", first, mine), ended("discarded", last, other), ended("discarded", last, "<\n"+mine+"=\n"+other+">\n"), false},
		"discarded for the same":           {ended("discarded", first, mine), ended("discarded", last, mine), ended("discarded", last, mine), true},
		"with a reason only here":          {ended("discarded", first, mine), ended("discarded", last, ""), ended("discarded", last, mine), true},
		"with a reason only there":         {ended("discarded", first, ""), ended("discarded", last, other), ended("discarded", last, other), true},
		"discarded at the same time":       {ended("discarded", first, mine), ended("discarded", first, other), ended("discarded", first, "<\n"+mine+"=\n"+other+">\n"), false},
		"deleted":                          {ended("deleted", deletedFirst, ""), ended("deleted", deletedLast, ""), ended("deleted", deletedLast, ""), true},
		"deleted after it was discarded":   {ended("deleted", deletedFirst, mine), ended("deleted", deletedLast, other), ended("deleted", deletedLast, "<\n"+mine+"=\n"+other+">\n"), false},
		"deleted there and discarded here": {ended("discarded", first, mine), ended("deleted", deletedLast, ""), "<\n" + ended("discarded", first, mine) + "=\n" + ended("deleted", deletedLast, "") + ">\n", false},
	} {
		joined, clean, err := records.Join(item("a", pending, "x"), item("b", test.ours, "x"), item("a", test.theirs, "x"), marked)

		if want := string(item("b", test.want, "x")); err != nil || clean != test.clean || !sameFields(string(joined), want) {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, joined, want)
		}
	}
}

func TestWhatIsWrittenByHandInTheLineOfTheStatusGoesWithIt(t *testing.T) {
	const commented = "status: pending # soon\n"
	joined, clean, err := records.Join(item("a", pending, "x"), item("b", pending, "x"), item("a", commented, "x"), marked)

	if want := string(item("b", commented, "x")); err != nil || !clean || string(joined) != want {
		t.Errorf("Join() = %v, %v\n%s\nwant\n%s", clean, err, joined, want)
	}
}

func TestTheHostWhoseChangeIsUndoneByAConclusionIsTheOtherWhenTheConclusionIsHere(t *testing.T) {
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"back to pending":          {going + older, closed + older, pending, "pending"},
		"taken over":               {going + older, closed + older, going + other, "in_progress"},
		"started":                  {pending, closed, going + other, "in_progress"},
		"started by both":          {pending, closed + mine, going + other, "in_progress"},
		"nothing there":            {going + older, closed + older, going + older, ""},
		"concluded there too":      {going + older, closed + older, closed + older, ""},
		"only taken over on both":  {going + older, going + mine, going + other, ""},
		"concluded before by hand": {closed, "status: discarded\n", pending, ""},
	} {
		got, became := records.UndoneThere(item("a", test.base, "x"), item("b", test.ours, "y"), item("c", test.theirs, "z"))
		if got != test.want || (became == "done") != (got != "") {
			t.Errorf("%s: UndoneThere() = %q, %q, want %q", name, got, became, test.want)
		}
	}
}
