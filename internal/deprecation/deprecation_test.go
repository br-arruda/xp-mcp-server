package deprecation_test

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
)

func TestTheWarningNamesWhatTakesThePlaceAndTheReleaseThatRemovesIt(t *testing.T) {
	going := deprecation.GoingAway{What: "xp install skill", InPlaceOf: "xp setup --only skill", RemovedIn: "0.10.0"}

	want := "xp install skill goes away in xp 0.10.0; use xp setup --only skill in its place"
	if got := going.Warning(); got != want {
		t.Errorf("the warning is %q, want %q", got, want)
	}
}
