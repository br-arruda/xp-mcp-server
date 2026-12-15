package core

import (
	"errors"
	"fmt"
	"slices"
)

const StoryPointScale = "1, 2, 3, 5, 8, 13 or 21"

var storyPoints = []float64{1, 2, 3, 5, 8, 13, 21}

func ValidateStoryDocument(document map[string]any) error {
	if err := checkTextList("story", "acceptance_criteria", "criterion", document["acceptance_criteria"]); err != nil {
		return err
	}
	if err := refuseServerWrittenFields("story", document, serverWrittenFields); err != nil {
		return err
	}
	if points, given := document["points"]; given {
		number, isNumber := points.(float64)
		if !isNumber {
			return errors.New(`the story field "points" must be a number, one of ` + StoryPointScale + `; a time box belongs to a spike`)
		}
		if !slices.Contains(storyPoints, number) {
			return fmt.Errorf(`the story field "points" is %v and must be one of %s`, number, StoryPointScale)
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
