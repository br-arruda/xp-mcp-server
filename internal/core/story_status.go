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
}

func (w Workspace) ChangeStoryStatus(change StatusChange) (Story, error) {
	project, err := w.chooseProject(change.Project)
	if err != nil {
		return Story{}, err
	}
	name := StoryName{Project: change.Project, Iteration: change.Iteration, Label: change.Label}
	var story Story
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		story, err = findStory(tx, project.label, name)
		if err != nil {
			return err
		}
		if err := checkStatusChange(story, change.Status, change.Reason); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE records SET status = ?1, updated_at = `+now+`,
				closed_at = CASE WHEN ?1 IN ('done', 'discarded') THEN `+now+` END,
				document = CASE ?1
					WHEN 'in_progress' THEN json_set(document, '$.started_at', `+now+`)
					WHEN 'pending' THEN json_remove(document, '$.started_at')
					WHEN 'discarded' THEN json_set(document, '$.discard_reason', ?3)
					ELSE document
				END
			WHERE id = ?2`, change.Status, story.ID, change.Reason)
		if err != nil {
			return err
		}
		story, err = findStory(tx, project.label, name)
		return err
	})
	return story, err
}

var storyStatuses = []string{"pending", "in_progress", "done", "discarded"}

func checkStatusChange(story Story, to, reason string) error {
	if !slices.Contains(storyStatuses, to) {
		quoted := make([]string, len(storyStatuses))
		for i, status := range storyStatuses {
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
	if to == "discarded" && reason == "" {
		return fmt.Errorf("discarding a story needs the argument %q", "reason")
	}
	return nil
}

func (s Story) closed() bool {
	return s.Status == "done" || s.Status == "discarded"
}

func (s Story) since() string {
	if s.Status == "in_progress" {
		return s.StartedAt
	}
	return s.UpdatedAt
}
