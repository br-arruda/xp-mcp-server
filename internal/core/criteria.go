package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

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
	notMet := slices.DeleteFunc(held.Criteria(), func(c records.Criterion) bool { return c.IsMet })
	if len(notMet) == 0 {
		return nil
	}
	return fmt.Errorf("story %d cannot be done while these acceptance criteria are not met:%s\n"+
		"With change_item or xp edit, mark as met each one that was verified, and one that starts with (client) only after the person "+
		"validated it: ask them. Take out one that will not be met, and write why in the decisions",
		held.Number, listedCriteria(notMet))
}

// editsOfCriteria writes again the criteria that came in a text, because only the writer of the section gives them boxes.
func editsOfCriteria(held, written records.Item) []records.Edit {
	if written.AcceptanceCriteria == held.AcceptanceCriteria {
		return nil
	}
	return []records.Edit{records.SetSection(criteriaField, written.AcceptanceCriteria)}
}
