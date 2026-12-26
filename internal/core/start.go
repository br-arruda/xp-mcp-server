package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// AlreadyInProgress refuses the start of an item that somebody has.
type AlreadyInProgress struct{ text string }

func (a AlreadyInProgress) Error() string { return a.text }

func whoHas(item records.Item) string {
	return StartInWords(item.StartedOn, item.StartedBy, item.Holder, item.StartedAt)
}

// StartInWords answers where, by whom and since when an item is in progress, in the local time of the
// person, or nothing when nobody is known.
func StartInWords(host, by string, holder records.Holder, at string) string {
	return startInWords(host, by, holder, "since", at)
}

func startInWords(host, by string, holder records.Holder, when, at string) string {
	var known []string
	if host != "" {
		known = append(known, "on "+host)
	}
	if by != "" {
		known = append(known, fmt.Sprintf("by %q", by))
	}
	if holder.Agent != "" {
		known = append(known, fmt.Sprintf("agent %q", holder.Agent))
	}
	if holder.Worktree != "" {
		known = append(known, fmt.Sprintf("worktree %q", holder.Worktree))
	}
	if holder.Branch != "" {
		known = append(known, fmt.Sprintf("branch %q", holder.Branch))
	}
	if at != "" {
		known = append(known, when+" "+LocalTime(at))
	}
	return strings.Join(known, ", ")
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
	if who := startInWords(one.On, one.By, records.Holder{}, "at", one.At); who != "" {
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
