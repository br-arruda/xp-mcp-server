package core

import (
	"errors"
	"slices"
)

const discoveryField = "discovery"

var spikeServerWrittenFields = append(slices.Clone(serverWrittenFields), serverWrittenField{discoveryField, "is concluded"})

func ValidateSpikeDocument(document map[string]any) error {
	if err := checkTextList("spike", "uncertainties", "uncertainty", document["uncertainties"]); err != nil {
		return err
	}
	timeBox, given := document["time_box"]
	if !given {
		return missingField("spike", "time_box")
	}
	if text, isText := timeBox.(string); !isText || text == "" {
		return errors.New(`the spike field "time_box" must be a text that is not empty, such as "2h" or "30min"`)
	}
	return refuseServerWrittenFields("spike", document, spikeServerWrittenFields)
}
