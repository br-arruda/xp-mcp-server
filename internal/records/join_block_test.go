package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheDateOfABlockIsNoConflictAndStaysWithTheReasonThatIsKept(t *testing.T) {
	with := func(reason, date string) string {
		return strings.Replace(whole, "---\n# it", "blocked: "+reason+"\nblocked_at: "+date+"\n---\n# it", 1)
	}
	first, second, third := with("a", "2026-01-01"), with("a", "2026-01-02T10:00:00Z"), with("a", "2026-01-03")
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"the same reason on both, the earliest here":  {whole, second, third, second},
		"the same reason on both, the earliest there": {whole, third, second, second},
		"blocked again on one side":                   {first, second, first, second},
		"taken away on one side":                      {first, whole, first, whole},
	} {
		joined, clean, err := records.Join([]byte(test.base), []byte(test.ours), []byte(test.theirs), marked)
		if err != nil || !clean || string(joined) != test.want {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, joined, test.want)
		}
	}

	other := with("b", "2026-01-01")
	for _, sides := range [][2]string{{whole, other}, {other, whole}} {
		joined, clean, err := records.Join([]byte(first), []byte(sides[0]), []byte(sides[1]), marked)
		if err != nil || clean || strings.Count(string(joined), "blocked: b\n") != 1 || strings.Count(string(joined), "blocked_at: 2026-01-01\n") != 1 {
			t.Errorf("Join() = %v, %v\n%s\nwant a conflict of the reason, with its date", clean, err, joined)
		}
	}
}
