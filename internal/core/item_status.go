package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type StatusChange struct {
	Project   string
	Iteration string
	Label     string
	Status    string
	Reason    string
	By        string
}

func (w Workspace) ChangeItemStatus(change StatusChange) (Item, error) {
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Item{}, err
	}
	labels := ItemLabels{Project: change.Project, Iteration: change.Iteration, Label: change.Label}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels)
		if err != nil {
			return err
		}
		if err := checkStatusChange(item, change.Status, change.Reason); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE records SET status = :to, updated_at = `+now+`,
				closed_at = CASE WHEN :to IN (:done, :discarded) THEN `+now+` END,
				document = CASE :to
					WHEN :in_progress THEN CASE :by
						WHEN '' THEN json_set(document, '$.started_at', `+now+`)
						ELSE json_set(document, '$.started_at', `+now+`, '$.started_by', :by)
					END
					WHEN :pending THEN json_remove(document, '$.started_at', '$.started_by')
					WHEN :discarded THEN json_set(document, '$.discard_reason', :reason)
					ELSE document
				END
			WHERE id = :id`,
			sql.Named("to", change.Status), sql.Named("id", item.ID), sql.Named("reason", change.Reason), sql.Named("by", change.By),
			sql.Named("pending", statusPending), sql.Named("in_progress", statusInProgress),
			sql.Named("done", statusDone), sql.Named("discarded", statusDiscarded))
		if err != nil {
			return err
		}
		item, err = findItem(tx, project.label, labels)
		return err
	})
	return item, err
}

// ArgumentError keeps the name of an argument apart from the rest of its message, so that the
// command line can name its own flag in its place.
type ArgumentError struct{ Before, Argument, After string }

func (e ArgumentError) Error() string {
	return e.Before + `the argument "` + e.Argument + `"` + e.After
}

func checkStatusChange(item Item, to, reason string) error {
	if !slices.Contains(itemStatuses, to) {
		quoted := make([]string, len(itemStatuses))
		for i, status := range itemStatuses {
			quoted[i] = strconv.Quote(status)
		}
		return fmt.Errorf("unknown %s status %q; use one of %s", item.Type, to, strings.Join(quoted, ", "))
	}
	if item.closed() {
		return fmt.Errorf("%s %q is %s since %s; a done or discarded %s never changes again",
			item.Type, item.Label, item.Status, item.ClosedAt, item.Type)
	}
	if item.Status == to {
		return fmt.Errorf("%s %q is already %s since %s", item.Type, item.Label, item.Status, item.since())
	}
	if to == statusDiscarded && reason == "" {
		return ArgumentError{Before: "discarding a " + item.Type + " needs ", Argument: "reason"}
	}
	if to != statusDiscarded && reason != "" {
		return ArgumentError{Argument: "reason", After: " applies only to a discard"}
	}
	return nil
}

func (item Item) closed() bool {
	return item.Status == statusDone || item.Status == statusDiscarded
}

func (item Item) since() string {
	if item.Status == statusInProgress && item.StartedBy != "" {
		return fmt.Sprintf("%s by %q", item.StartedAt, item.StartedBy)
	}
	if item.Status == statusInProgress {
		return item.StartedAt
	}
	return item.UpdatedAt
}
