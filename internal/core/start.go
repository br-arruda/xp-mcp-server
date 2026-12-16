package core

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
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
func StartInWords(host, by, at string) string { return startInWords(host, by, "since", at) }

func startInWords(host, by, when, at string) string {
	var known []string
	if host != "" {
		known = append(known, "on "+host)
	}
	if by != "" {
		known = append(known, fmt.Sprintf("by %q", by))
	}
	if at != "" {
		known = append(known, when+" "+localTime(at))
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
	return fmt.Sprintf("agree with who has it, or, with the yes of the person, take it over with xp status --take-over %d in_progress, or with take_over in the tool", number)
}

// AlreadyStarted is an item that was started here when another host had already started it.
type AlreadyStarted struct {
	gitstore.AlreadyStarted
	Notice string `json:"notice"`
}

func (w Workspace) say(one gitstore.AlreadyStarted) AlreadyStarted {
	one.Project = strings.TrimPrefix(one.Project, w.name()+"/")
	if one.Undone != "" {
		did := "started"
		if one.Undone == statusPending {
			did = "put back to pending"
		}
		return AlreadyStarted{one, fmt.Sprintf("%s %d (project %s) was %s here while another host concluded it; it stays %s",
			one.Type, one.Number, one.Project, did, one.Became)}
	}
	what := "changed on another host when it was started here"
	if who := startInWords(one.On, one.By, "at", one.At); who != "" {
		what = "started " + who
	}
	return AlreadyStarted{one, fmt.Sprintf("%s %d (project %s) was already %s; %s", one.Type, one.Number, one.Project, what, whatToDo(one))}
}

func whatToDo(one gitstore.AlreadyStarted) string {
	switch {
	case one.Became == "":
		return "it is not yours: " + howToTakeOver(one.Number)
	case one.BecameHere:
		return "it is " + one.Became + " here, so tell who started it there"
	}
	return "it is " + one.Became + " there, so there is nothing to take over"
}

// AlreadyStarted answers what this host started and is of another, and was not told yet.
func (w Workspace) AlreadyStarted() []AlreadyStarted {
	if w.exchanges == nil {
		return nil
	}
	var all []AlreadyStarted
	for _, place := range slices.Concat(w.exchanges.places, w.exchanges.synced) {
		for _, one := range w.untoldStarts(place) {
			all = append(all, w.say(one))
		}
	}
	return all
}

// LostStart tells whether the item that was just written is of another host, which started it first.
func (w Workspace) LostStart(item Item) bool {
	return slices.ContainsFunc(w.exchanges.lost, func(one gitstore.AlreadyStarted) bool {
		return one.Project == w.name()+"/"+item.Project && one.Number == item.Number
	})
}
