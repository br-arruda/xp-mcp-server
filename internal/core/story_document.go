package core

import (
	"errors"
	"fmt"
)

const acceptanceCriteria = "acceptance_criteria"

var serverWrittenFields = []struct{ name, when string }{
	{"started_at", "the story starts"},
	{"started_by", "the story starts"},
	{"discard_reason", "the story is discarded"},
}

func ValidateStoryDocument(document map[string]any) error {
	if err := checkCriteria(document[acceptanceCriteria]); err != nil {
		return err
	}
	for _, field := range serverWrittenFields {
		if _, given := document[field.name]; given {
			return fmt.Errorf("the story field %q is written by the server when %s; leave it out", field.name, field.when)
		}
	}
	if points, given := document["points"]; given {
		if _, isNumber := points.(float64); !isNumber {
			return errors.New(`the story field "points" must be a number; a time box belongs to a spike`)
		}
	}
	for _, field := range []string{"theme", "origin"} {
		if value, given := document[field]; given {
			if _, isText := value.(string); !isText {
				return fmt.Errorf("the story field %q must be a text", field)
			}
		}
	}
	return nil
}

func checkCriteria(value any) error {
	if value == nil {
		return fmt.Errorf("the story document is missing the field %q", acceptanceCriteria)
	}
	criteria, isList := value.([]any)
	if !isList {
		return fmt.Errorf("the story field %q must be a list of texts", acceptanceCriteria)
	}
	if len(criteria) == 0 {
		return fmt.Errorf("the story field %q is empty; give at least one criterion", acceptanceCriteria)
	}
	for _, criterion := range criteria {
		if text, isText := criterion.(string); !isText || text == "" {
			return fmt.Errorf("the story field %q must be a list of texts that are not empty", acceptanceCriteria)
		}
	}
	return nil
}
