package core

import (
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// editsOfCriteria writes again the criteria that came in a text, because only the writer of the section gives them boxes.
func editsOfCriteria(held, written records.Item) []records.Edit {
	if written.AcceptanceCriteria == held.AcceptanceCriteria {
		return nil
	}
	return []records.Edit{records.SetSection(criteriaField, written.AcceptanceCriteria)}
}
