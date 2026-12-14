package core

import (
	"errors"
	"fmt"
)

func ValidateStoryDocument(document map[string]any) error {
	if err := checkTextList("story", "acceptance_criteria", "criterion", document["acceptance_criteria"]); err != nil {
		return err
	}
	if err := refuseServerWrittenFields("story", document, serverWrittenFields); err != nil {
		return err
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
