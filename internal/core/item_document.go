package core

import (
	"fmt"
)

type serverWrittenField struct{ name, when string }

var serverWrittenFields = []serverWrittenField{
	{"started_at", "starts"},
	{"started_by", "starts"},
	{"discard_reason", "is discarded"},
	{"status_before_deletion", "is deleted"},
	{"deleted_at", "is deleted"},
	{"text_place", "has its text written"},
}

func refuseServerWrittenFields(recordType string, document map[string]any, fields []serverWrittenField) error {
	for _, field := range fields {
		if _, given := document[field.name]; given {
			return fmt.Errorf("the %s field %q is written by the server when the %s %s; leave it out",
				recordType, field.name, recordType, field.when)
		}
	}
	return nil
}

func checkTextList(recordType, field, oneOf string, value any) error {
	if value == nil {
		return missingField(recordType, field)
	}
	texts, isList := value.([]any)
	if !isList {
		return fmt.Errorf("the %s field %q must be a list of texts", recordType, field)
	}
	if len(texts) == 0 {
		return fmt.Errorf("the %s field %q is empty; give at least one %s", recordType, field, oneOf)
	}
	for _, text := range texts {
		if text, isText := text.(string); !isText || text == "" {
			return fmt.Errorf("the %s field %q must be a list of texts that are not empty", recordType, field)
		}
	}
	return nil
}

func missingField(recordType, field string) error {
	return fmt.Errorf("the %s document is missing the field %q", recordType, field)
}
