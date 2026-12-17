package core

import "time"

// LocalTime answers the instant of a record as a person reads it on this host. A date that a person wrote
// with no time stays as it is.
func LocalTime(text string) string {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return text
	}
	return at.Local().Format("2006-01-02 15:04")
}

// InstantOf takes a date with no time for the start of that day on this host, so that an order by it agrees
// with the days that LocalTime shows. What is not a date comes first.
func InstantOf(text string) time.Time {
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at
	}
	at, _ := time.ParseInLocation(time.DateOnly, text, time.Local)
	return at
}

// Days are those of this host from the start of one to the end of another; an end that is not given is open.
type Days struct{ Since, Until time.Time }

func (d Days) have(text string) bool {
	if d == (Days{}) {
		return true
	}
	at := InstantOf(text)
	return !at.IsZero() && !at.Before(d.Since) && (d.Until.IsZero() || at.Before(d.Until.AddDate(0, 0, 1)))
}
