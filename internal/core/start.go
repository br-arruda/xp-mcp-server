package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// AlreadyInProgress refuses the start of an item that somebody has.
type AlreadyInProgress struct{ text string }

func (a AlreadyInProgress) Error() string { return a.text }

func whoHas(item records.Item) string {
	return StartInWords(item.StartedOn, item.StartedBy, item.StartedAt)
}

// StartInWords answers where, by whom and since when an item is in progress, in the local time of the
// person, or nothing when nobody is known.
func StartInWords(host, by, at string) string {
	var known []string
	if host != "" {
		known = append(known, "on "+host)
	}
	if by != "" {
		known = append(known, fmt.Sprintf("by %q", by))
	}
	if at != "" {
		known = append(known, "since "+localTime(at))
	}
	return strings.Join(known, ", ")
}

// A date that a person wrote with no time stays as it is.
func localTime(text string) string {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return text
	}
	return at.Local().Format("2006-01-02 15:04")
}

func howToTakeOver(number int) string {
	return fmt.Sprintf("agree with who has it, or take it over with xp status --take-over %d in_progress, or with take_over in the tool", number)
}
