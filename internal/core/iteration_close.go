package core

import (
	"database/sql"
	"fmt"
	"strings"
)

type IterationClosing struct {
	Project string
	Label   string
	Reason  string
}

const (
	endingFinished = "finished"
	endingEnded    = "ended"
)

func (w Workspace) CloseIteration(closing IterationClosing) (Iteration, error) {
	project, err := w.chooseProject(closing.Project)
	if err != nil {
		return Iteration{}, err
	}
	iteration := Iteration{Label: closing.Label, Status: statusClosed, Reason: closing.Reason}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		id, err := findOpenIteration(tx, project.label, closing.Label, "a closed iteration never reopens")
		if err != nil {
			return err
		}
		if err := refuseOpenItems(tx, id, closing.Label); err != nil {
			return err
		}
		if iteration.Ending, err = ending(tx, id, closing.Reason); err != nil {
			return err
		}
		return tx.QueryRow(`UPDATE records SET status = :closed, closed_at = `+now+`, updated_at = `+now+`,
				document = CASE :reason
					WHEN '' THEN json_set(document, '$.ending', :ending)
					ELSE json_set(document, '$.ending', :ending, '$.reason', :reason)
				END
			WHERE id = :id RETURNING id, title, created_at, closed_at`,
			sql.Named("closed", iteration.Status), sql.Named("ending", iteration.Ending),
			sql.Named("reason", iteration.Reason), sql.Named("id", id)).
			Scan(&iteration.ID, &iteration.Title, &iteration.CreatedAt, &iteration.ClosedAt)
	})
	return iteration, err
}

func refuseOpenItems(tx *sql.Tx, iteration int64, label string) error {
	items, err := openItems(tx, iteration)
	if err != nil || len(items) == 0 {
		return err
	}
	open := make([]string, len(items))
	for i, item := range items {
		open[i] = fmt.Sprintf("%s %q (%s)", item.Type, item.Label, item.Status)
	}
	return fmt.Errorf("iteration %q still has open items: %s; it closes only when each is done or discarded",
		label, strings.Join(open, ", "))
}

func ending(tx *sql.Tx, iteration int64, reason string) (string, error) {
	var discarded bool
	err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM records WHERE type IN `+itemTypes+` AND parent = ? AND status = ?)`,
		iteration, statusDiscarded).Scan(&discarded)
	switch {
	case err != nil:
		return "", err
	case !discarded && reason != "":
		return "", ArgumentError{Argument: "reason", After: " applies only to closing an iteration with a discarded item"}
	case !discarded:
		return endingFinished, nil
	case reason == "":
		return "", ArgumentError{
			Before: "closing an iteration with a discarded item needs ", Argument: "reason",
			After: ": what was not delivered and why, or that the discarded item was replaced by another",
		}
	default:
		return endingEnded, nil
	}
}
