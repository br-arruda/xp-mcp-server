package core

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Marks are of the acceptance criteria of a story or a bug, by their places in the section, from 1.
type Marks struct {
	Met    []int
	NotMet []int
	// The day on which the person validated the criteria that only they can.
	ValidatedOn string
}

func (m Marks) AreNone() bool { return len(m.Met) == 0 && len(m.NotMet) == 0 && m.ValidatedOn == "" }

func (m Marks) String() string {
	var parts []string
	for _, marked := range []struct {
		places []int
		as     string
	}{{m.Met, " met"}, {m.NotMet, " not met"}} {
		if len(marked.places) > 0 {
			parts = append(parts, inWords(marked.places)+marked.as)
		}
	}
	return "acceptance criteria " + strings.Join(parts, ", ")
}

// withMarks answers the fields with the whole section as the marks leave it.
func (m Marks) withMarks(held records.Item, fields map[string]any) (map[string]any, error) {
	if m.AreNone() {
		return fields, nil
	}
	if len(held.Criteria()) == 0 {
		return nil, fmt.Errorf("%s %d has no acceptance criteria to mark", held.Type, held.Number)
	}
	if _, isGiven := fields[criteriaField]; isGiven {
		return nil, fmt.Errorf("give either the acceptance criteria whole, with their boxes, or the places of the ones to mark, not both")
	}
	if err := m.refuse(held); err != nil {
		return nil, err
	}
	marked := maps.Clone(fields)
	if marked == nil {
		marked = map[string]any{}
	}
	marked[criteriaField] = records.MarkCriteria(held.AcceptanceCriteria, m.Met, m.NotMet, m.ValidatedOn)
	return marked, nil
}

func (m Marks) refuse(held records.Item) error {
	criteria := held.Criteria()
	for _, place := range slices.Concat(m.Met, m.NotMet) {
		if place < 1 || place > len(criteria) {
			return fmt.Errorf("%s %d has no acceptance criterion %d; they go from 1 to %d, in the order of the section", held.Type, held.Number, place, len(criteria))
		}
		if slices.Contains(m.Met, place) && slices.Contains(m.NotMet, place) {
			return fmt.Errorf("the acceptance criterion %d is given both as met and as not met", place)
		}
	}
	if m.ValidatedOn != "" && !isDayGone(m.ValidatedOn) {
		return ArgumentError{Argument: "validated_on", After: fmt.Sprintf(" is %q, a day after today or none; give the day on which they validated it, as 2026-12-17", m.ValidatedOn)}
	}
	ofClient := slices.DeleteFunc(criteria, func(c records.Criterion) bool { return !c.IsOfClient || !slices.Contains(m.Met, c.Place) })
	if len(ofClient) > 0 && m.ValidatedOn == "" {
		return ArgumentError{Before: "only the person can validate what starts with (client):" + listedCriteria(ofClient) + "\nAsk them, and only with their yes give ",
			Argument: "validated_on", After: ", the day on which they validated it"}
	}
	if len(ofClient) == 0 && m.ValidatedOn != "" {
		return ArgumentError{Argument: "validated_on", After: " applies only to marking as met a criterion that starts with (client)"}
	}
	return nil
}

func listedCriteria(criteria []records.Criterion) string {
	var list strings.Builder
	for _, c := range criteria {
		client := ""
		if c.IsOfClient {
			client = "(client) "
		}
		list.WriteString("\n  " + strconv.Itoa(c.Place) + ". " + client + firstWords(c.Text))
	}
	return list.String()
}

func firstWords(text string) string {
	const most = 80
	if letters := []rune(text); len(letters) > most {
		text = string(letters[:most])
		return text[:max(strings.LastIndex(text, " "), most/2)] + "..."
	}
	return text
}

func refuseNotMet(held records.Item) error {
	criteria := held.Criteria()
	if held.Type == storyType && len(criteria) == 0 {
		return fmt.Errorf("story %d cannot be done with no acceptance criterion; write them, with change_item or xp edit, and mark each one that was verified", held.Number)
	}
	notMet := slices.DeleteFunc(criteria, func(c records.Criterion) bool { return c.IsMet })
	if len(notMet) == 0 {
		return nil
	}
	return fmt.Errorf("%s %d cannot be done while these acceptance criteria are not met:%s\n"+
		"With change_item or xp edit, mark as met each one that was verified, and one that starts with (client) only after the person "+
		"validated it: ask them. Take out one that will not be met, and write why in the decisions",
		held.Type, held.Number, listedCriteria(notMet))
}

// isDayGone is of a day as 2026-12-17 that is not after today, on this host.
func isDayGone(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && day <= time.Now().Format(time.DateOnly)
}

// refuseNotSaid is for a text that may be of an assistant: that the client validated something is said with a day that came.
// What was already met, with the same words, stays as it was. A criterion of the client may come with other words, or in
// another place, so both are looked at.
func refuseNotSaid(before, after string) error {
	old := (records.Item{AcceptanceCriteria: before}).Criteria()
	byText := map[string]records.Criterion{}
	for _, c := range old {
		byText[c.Text] = c
	}
	// As it is written, where a box outside a list goes into one.
	written := records.MarkCriteria(after, nil, nil, "")
	for _, c := range (records.Item{AcceptanceCriteria: written}).Criteria() {
		same, kept := byText[c.Text]
		wasOfClient := kept && same.IsOfClient || c.Place <= len(old) && old[c.Place-1].IsOfClient
		isTicked := c.IsMet && (!kept || !same.IsMet)
		if isTicked && (c.IsOfClient || wasOfClient) && !isDayGone(c.ValidatedOn) {
			return fmt.Errorf("only the person can validate the acceptance criterion %d, %q: ask them, and only with their yes mark it, "+
				"with the day on which they did, as in - [x] (client, 2026-12-17)", c.Place, firstWords(c.Text))
		}
	}
	return nil
}

// editsOfCriteria writes again the criteria that came in a text, because only the writer of the section gives them boxes.
func editsOfCriteria(held, written records.Item) []records.Edit {
	if written.AcceptanceCriteria == held.AcceptanceCriteria {
		return nil
	}
	return []records.Edit{records.SetSection(criteriaField, written.AcceptanceCriteria)}
}
