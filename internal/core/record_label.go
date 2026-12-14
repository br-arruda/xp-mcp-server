package core

import (
	"database/sql"
	"fmt"
)

func checkLabelAndTitle(recordType, label, title string) error {
	for _, field := range []struct{ name, value string }{{"label", label}, {"title", title}} {
		if field.value == "" {
			return fmt.Errorf("the %s field %q is empty", recordType, field.name)
		}
	}
	return nil
}

func labelTaken(tx *sql.Tx, recordType string, parent int64, label string) (bool, error) {
	var taken bool
	err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM records WHERE type = ? AND parent = ? AND label = ?)`,
		recordType, parent, label).Scan(&taken)
	return taken, err
}
