package core

import "database/sql"

func labelTaken(tx *sql.Tx, recordType string, parent int64, label string) (bool, error) {
	var taken bool
	err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM records WHERE type = ? AND parent = ? AND label = ?)`,
		recordType, parent, label).Scan(&taken)
	return taken, err
}
