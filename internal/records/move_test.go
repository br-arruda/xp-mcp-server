package records_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestAnItemMovesByTheFieldOfItsIterationAlone(t *testing.T) {
	const content = "---\nstatus: pending\niteration: 6 # soon\norigin: b\n---\n# a\n\n## Acceptance criteria\n\nOne\n"
	for iteration, want := range map[int]string{7: "iteration: 7 # soon\n", 0: ""} {
		checkReplaced(t, content, change(t, storyPath, content, records.SetIteration(iteration)), "iteration: 6 # soon\n", want)
	}
	const unplanned = "---\nstatus: pending\n---\n# a\n\n## Acceptance criteria\n\nOne\n"
	checkReplaced(t, unplanned, change(t, storyPath, unplanned, records.SetIteration(6)), "pending\n", "pending\niteration: 6\n")
}

func TestAnItemFollowsTheNewNumberOfItsIterationUnlessItWasInTheOtherOne(t *testing.T) {
	in := func(number string) string {
		return "---\nstatus: pending\niteration: " + number + "\n---\n# a\n\n## Acceptance criteria\n\nOne\n"
	}
	for _, c := range []struct{ base, ours, want string }{
		{"", in("7"), in("9")}, {in("6"), in("7"), in("9")}, {in("7"), in("7"), in("7")}, {"", in("6"), in("6")}, {"", "broken", "broken"},
	} {
		if got := records.FollowIteration(storyPath, []byte(c.base), []byte(c.ours), map[int]int{7: 9}); string(got) != c.want {
			t.Errorf("from %q, %q is now %q, want %q", c.base, c.ours, got, c.want)
		}
	}
}
