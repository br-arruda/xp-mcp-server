package records

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	acceptanceCriteria = "acceptance_criteria"
	uncertainties      = "uncertainties"
	findings           = "findings"

	sectionsField = "sections"
	dependsOn     = "depends_on"
)

var englishSections = map[string]string{
	acceptanceCriteria: "Acceptance criteria",
	uncertainties:      "Uncertainties",
	findings:           "Findings",
}

type schema struct {
	record   string
	fields   []field
	sections []neededSection
}

type field struct {
	name   string
	needed need
	// What to write in place of a value that is not accepted, or nothing; a field without it is a
	// text of the person, where YAML may hide a part.
	correct func(value string) string
	fields  []field
	// A list of numbers of stories and spikes, in place of one value.
	numbers bool
}

type neededSection struct {
	id     string
	needed need
}

// The zero need is of what may be absent.
type need struct {
	always    bool
	field, is string
}

var always = need{always: true}

func when(field, is string) need {
	return need{field: field, is: is}
}

func (n need) holds(values map[string]string, prefix string) bool {
	return n.always || n.field != "" && values[prefix+n.field] == n.is
}

var itemFields = []field{
	{name: "title", needed: always},
	{name: "status", needed: always, correct: oneOf("pending", "in_progress", "done", "discarded", "deleted")},
	{name: "position", correct: aPosition},
	{name: "priority", correct: oneOf("high", "normal", "low")},
	{name: dependsOn, numbers: true},
	{name: "created_at", correct: aDate},
	{name: "updated_at", correct: aDate},
	{name: "started_at", correct: aDate},
	{name: "started_by"},
	{name: "closed_at", correct: aDate},
	{name: "discard_reason", needed: when("status", "discarded")},
	{name: "status_before_deletion", needed: when("status", "deleted"), correct: oneOf("pending", "in_progress", "done", "discarded")},
	{name: "deleted_at", needed: when("status", "deleted"), correct: aDate},
	{name: "origin"},
	{name: "theme"},
}

var storySchema = schema{
	record:   "story",
	fields:   append(slices.Clone(itemFields), field{name: "points", correct: oneOf("1", "2", "3", "5", "8", "13", "21")}),
	sections: []neededSection{{acceptanceCriteria, always}},
}

var spikeSchema = schema{
	record:   "spike",
	fields:   append(slices.Clone(itemFields), field{name: "time_box", needed: always}),
	sections: []neededSection{{uncertainties, always}, {findings, when("status", "done")}},
}

var iterationSchema = schema{
	record: "iteration",
	fields: []field{
		{name: "title", needed: always},
		{name: "status", needed: always, correct: oneOf("open", "closed")},
		{name: "created_at", correct: aDate},
		{name: "updated_at", correct: aDate},
		{name: "closed_at", correct: aDate},
		{name: "ending", needed: when("status", "closed"), correct: oneOf("finished", "ended")},
		{name: "reason", needed: when("ending", "ended")},
	},
}

var destinationFields = []field{
	{name: "storage", needed: always, correct: oneOf("repository", "local")},
	{name: "path", needed: always},
}

var projectSchema = schema{
	record: "project",
	fields: []field{
		{name: "repository"},
		{name: "language", fields: []field{
			{name: "mode", needed: always, correct: oneOf("repository", "user", "fixed")},
			{name: "language", needed: when("mode", "fixed")},
		}},
		{name: "storage", fields: []field{
			{name: "project_document", fields: destinationFields},
			{name: "decisions", fields: destinationFields},
			{name: "contracts", fields: destinationFields},
			{name: "spikes", fields: destinationFields},
		}},
		{name: sectionsField, fields: []field{{name: acceptanceCriteria}, {name: uncertainties}, {name: findings}}},
	},
}

func schemaOf(file string) schema {
	switch path.Base(file) {
	case projectFile:
		return projectSchema
	case iterationFile:
		return iterationSchema
	case spikeFile:
		return spikeSchema
	default:
		return storySchema
	}
}

func fieldNamed(fields []field, name string) (field, bool) {
	n := slices.IndexFunc(fields, func(f field) bool { return f.name == name })
	if n < 0 {
		return field{}, false
	}
	return fields[n], true
}

func namesOf(fields []field) string {
	names := make([]string, len(fields))
	for n, f := range fields {
		names[n] = f.name
	}
	return strings.Join(names, ", ")
}

func oneOf(accepted ...string) func(string) string {
	last := len(accepted) - 1
	correction := strings.Join(accepted[:last], ", ") + " or " + accepted[last]
	return func(value string) string {
		if slices.Contains(accepted, value) {
			return ""
		}
		return correction
	}
}

func aPosition(value string) string {
	if number, err := strconv.Atoi(value); err != nil || number < 1 {
		return "a whole number from 1, such as 3"
	}
	return ""
}

func aDate(value string) string {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if _, err := time.Parse(layout, value); err == nil {
			return ""
		}
	}
	return "a date such as 2026-01-31 or 2026-01-31T10:00:00Z"
}
