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

func TestTwoConclusionsOfWhatEachStartedAreStillAConflict(t *testing.T) {
	joined, clean, err := records.Join(item("a", pending, "x"), item("a", "status: done\n"+mine, "x"), item("a", "status: discarded\n"+other, "x"), marked)

	if want := string(item("a", "<\nstatus: done\n=\nstatus: discarded\n>\n"+other, "x")); err != nil || clean || string(joined) != want {
		t.Errorf("Join() = %v, %v\n%s\nwant\n%s", clean, err, joined, want)
	}
}
