package core

import (
	"database/sql"
	"errors"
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
	var story Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		story, err = findItem(tx, project.label, labels)
		if err != nil {
			return err
		}
		if err := checkStatusChange(story, change.Status, change.Reason); err != nil {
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
			sql.Named("to", change.Status), sql.Named("id", story.ID), sql.Named("reason", change.Reason), sql.Named("by", change.By),
			sql.Named("pending", statusPending), sql.Named("in_progress", statusInProgress),
			sql.Named("done", statusDone), sql.Named("discarded", statusDiscarded))
		if err != nil {
			return err
		}
		story, err = findItem(tx, project.label, labels)
		return err
	})
	return story, err
}

var (
	ErrDiscardWithoutReason = errors.New(`discarding a story needs the argument "reason"`)
	ErrReasonWithoutDiscard = errors.New(`the argument "reason" applies only to a discard`)
)

func checkStatusChange(story Item, to, reason string) error {
	if !slices.Contains(itemStatuses, to) {
		quoted := make([]string, len(itemStatuses))
		for i, status := range itemStatuses {
			quoted[i] = strconv.Quote(status)
		}
		return fmt.Errorf("unknown story status %q; use one of %s", to, strings.Join(quoted, ", "))
	}
	if story.closed() {
		return fmt.Errorf("story %q is %s since %s; a done or discarded story never changes again",
			story.Label, story.Status, story.ClosedAt)
	}
	if story.Status == to {
		return fmt.Errorf("story %q is already %s since %s", story.Label, story.Status, story.since())
	}
	if to == statusDiscarded && reason == "" {
		return ErrDiscardWithoutReason
	}
	if to != statusDiscarded && reason != "" {
		return ErrReasonWithoutDiscard
	}
	return nil
}

func (s Item) closed() bool {
	return s.Status == statusDone || s.Status == statusDiscarded
}

func (s Item) since() string {
	if s.Status == statusInProgress && s.StartedBy != "" {
		return fmt.Sprintf("%s by %q", s.StartedAt, s.StartedBy)
	}
	if s.Status == statusInProgress {
		return s.StartedAt
	}
	return s.UpdatedAt
}
