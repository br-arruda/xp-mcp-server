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
	evidence           = "evidence"
	uncertainties      = "uncertainties"
	findings           = "findings"
	// The heading, in the findings of a bug, of what made it happen.
	rootCause = "root_cause"
	// The section, or the field that says in its place that there were none.
	decisions = "decisions"
	result    = "result"

	sectionsField     = "sections"
	dependsOn         = "depends_on"
	tagsField         = "tags"
	iterationField    = "iteration"
	repositoriesField = "repositories"
	blocked           = "blocked"
	needsRefinement   = "needs_refinement"
	isTrue            = "true"

	insane = "insane"
	lowest = "lowest"
)

var englishSections = map[string]string{
	acceptanceCriteria: "Acceptance criteria",
	evidence:           "Evidence",
	uncertainties:      "Uncertainties",
	findings:           "Findings",
	rootCause:          "Root cause",
	decisions:          "Decisions",
	result:             "Result",
}

// NoDecisions says that an item is known to have had no decision, so it is not a section that was forgotten.
const NoDecisions = "none"

type schema struct {
	record string
	// Its title is the first line of its text.
	isTitled bool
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
	// A list of numbers of stories, spikes and bugs, in place of one value.
	numbers bool
	// A list of tags, in place of one value.
	words bool
	// A list of repositories, each with its host, in place of one value.
	repositories bool
}

func (f field) isList() bool { return f.numbers || f.words || f.repositories }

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
	{name: "status", needed: always, correct: oneOf("pending", "in_progress", "done", "discarded", "deleted")},
	{name: iterationField, correct: aNumber},
	{name: "priority", correct: oneOf(insane, "high", "normal", "low", lowest)},
	{name: dependsOn, numbers: true},
	{name: needsRefinement, correct: onlyTrue},
	{name: "created_at", correct: aDate},
	{name: "updated_at", correct: aDate},
	{name: "started_at", correct: aDate},
	{name: "started_on"},
	{name: "started_by"},
	{name: "agent"},
	{name: "worktree"},
	{name: "branch"},
	{name: blocked},
	{name: "blocked_at", correct: aDate},
	{name: "closed_at", correct: aDate},
	{name: "discard_reason", needed: when("status", "discarded")},
	{name: "status_before_deletion", needed: when("status", "deleted"), correct: oneOf("pending", "in_progress", "done", "discarded")},
	{name: "deleted_at", needed: when("status", "deleted"), correct: aDate},
	{name: "origin"},
	{name: tagsField, words: true},
	{name: repositoriesField, repositories: true},
	{name: decisions, correct: noDecisions},
}

// Only who concludes an item is asked for them: the items that were done before there were these sections have none.
var outcomeSections = []neededSection{{id: decisions}, {id: result}}

var storySchema = schema{
	record:   "story",
	isTitled: true,
	fields:   append(slices.Clone(itemFields), field{name: "points", correct: oneOf("1", "2", "3", "5", "8", "13", "21")}),
	sections: append([]neededSection{{acceptanceCriteria, always}}, outcomeSections...),
}

var spikeSchema = schema{
	record:   "spike",
	isTitled: true,
	fields:   append(slices.Clone(itemFields), field{name: "time_box", needed: always}, field{name: code, correct: aCode}),
	sections: append([]neededSection{{uncertainties, always}, {findings, when("status", "done")}}, outcomeSections...),
}

var bugSchema = schema{
	record:   "bug",
	isTitled: true,
	fields:   itemFields,
	sections: append([]neededSection{{evidence, always}, {id: acceptanceCriteria}, {findings, when("status", "done")}}, outcomeSections...),
}

var iterationSchema = schema{
	record:   "iteration",
	isTitled: true,
	fields: []field{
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

var spikesFields = []field{
	destinationFields[0],
	{name: "path", needed: when("storage", "repository")},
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
			{name: "spikes", fields: spikesFields},
		}},
		{name: "worktrees", correct: oneOf("used", "none")},
		{name: "visibility", correct: oneOf("private", "public")},
		{name: "citations", correct: oneOf("when_public", "always", "never")},
		{name: sectionsField, fields: []field{
			{name: acceptanceCriteria}, {name: evidence}, {name: uncertainties}, {name: findings}, {name: rootCause}, {name: decisions}, {name: result},
		}},
	},
}

// What a file needs is also of what its fields say.
func (d *document) schemaOf(file string) schema {
	accepted := schemaOf(file)
	if d.valueOf(iterationField).Value == "" || d.valueOf(needsRefinement).Value == isTrue {
		return accepted.withOnlyATitle()
	}
	return accepted
}

// withOnlyATitle is for an item whose rest may be known only when it is planned or refined.
func (s schema) withOnlyATitle() schema {
	s.fields, s.sections = slices.Clone(s.fields), slices.Clone(s.sections)
	for n, f := range s.fields {
		if f.needed == always && f.name != "status" {
			s.fields[n].needed = need{}
		}
	}
	for n, section := range s.sections {
		if section.needed == always {
			s.sections[n].needed = need{}
		}
	}
	return s
}

func schemaOf(file string) schema {
	if path.Base(file) == projectFile {
		return projectSchema
	}
	if isIteration(file) {
		return iterationSchema
	}
	switch TypeIn(file) {
	case spike:
		return spikeSchema
	case bug:
		return bugSchema
	}
	return storySchema
}

func fieldNamed(fields []field, name string) (field, bool) {
	n := slices.IndexFunc(fields, func(f field) bool { return f.name == name })
	if n < 0 {
		return field{}, false
	}
	return fields[n], true
}

func namesOf(fields []field) string {
	var names []string
	for _, f := range fields {
		names = append(names, f.name)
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

func onlyTrue(value string) string {
	if value == isTrue {
		return ""
	}
	return isTrue + ", or take the field out"
}

func noDecisions(value string) string {
	if value == NoDecisions {
		return ""
	}
	return NoDecisions + ", or take the field out and write the decisions in their section"
}

func aNumber(value string) string {
	if number, err := strconv.Atoi(value); err == nil && number > 0 && strconv.Itoa(number) == value {
		return ""
	}
	return "the number of an iteration, such as 6, or take the field out for the backlog"
}

func aDate(value string) string {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if _, err := time.Parse(layout, value); err == nil {
			return ""
		}
	}
	return "a date such as 2026-01-31 or 2026-01-31T10:00:00Z"
}
