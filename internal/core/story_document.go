package core

import (
	"errors"
	"fmt"
)

const acceptanceCriteria = "acceptance_criteria"

func ValidateStoryDocument(document map[string]any) error {
	if err := checkCriteria(document[acceptanceCriteria]); err != nil {
		return err
	}
	if _, given := document["started_at"]; given {
		return errors.New(`the story field "started_at" is written by the server when the story starts; leave it out`)
	}
	if points, given := document["points"]; given {
		switch points.(type) {
		case string, float64:
		default:
			return errors.New(`the story field "points" must be a text or a number`)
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
