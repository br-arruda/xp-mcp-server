package core

import (
	"testing"
	"time"
)

func TestADayBelongsToTheCalendarOfTheHostAlsoWhenTheClockChangesAtMidnight(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Local
	t.Cleanup(func() { time.Local = before })
	time.Local = santiago
	sixth := Days{Since: "2026-09-06", Until: "2026-09-06"}
	for text, want := range map[string]bool{
		"2026-09-06T03:30:00Z": false, "2026-09-06T04:00:00Z": true, "2026-09-07T02:30:00Z": true, "2026-09-07T03:00:00Z": false,
		"2026-09-06": true, "2026-09-05": false, "": false, "soon": false,
	} {
		if sixth.have(text) != want {
			t.Errorf("the 6th has %q = %v, want %v", text, !want, want)
		}
	}
}
