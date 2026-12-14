package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

type NewStory struct {
	Project   string
	Iteration string
	Label     string
	Title     string
	Document  map[string]any
}

type Story struct {
	ID        int64          `json:"id"`
	Iteration string         `json:"iteration"`
	Label     string         `json:"label"`
	Title     string         `json:"title"`
	Status    string         `json:"status"`
	Position  int64          `json:"position"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
	StartedAt string         `json:"started_at,omitempty"`
	StartedBy string         `json:"started_by,omitempty"`
	ClosedAt  string         `json:"closed_at,omitempty"`
	Document  map[string]any `json:"document"`
}

func (w Workspace) CreateStory(request NewStory) (Story, error) {
	if err := checkLabelAndTitle("story", request.Label, request.Title); err != nil {
		return Story{}, err
	}
	if err := ValidateStoryDocument(request.Document); err != nil {
		return Story{}, err
	}
	document, err := json.Marshal(request.Document)
	if err != nil {
		return Story{}, err
	}
	project, err := w.chooseProject(request.Project)
	if err != nil {
		return Story{}, err
	}
	story := Story{
		Iteration: request.Iteration, Label: request.Label, Title: request.Title,
		Status: storyPending, Document: request.Document,
	}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		iteration, err := findIteration(tx, project.label, story.Iteration)
		if err != nil {
			return err
		}
		taken, err := labelTaken(tx, "story", iteration, story.Label)
		if err != nil {
			return err
		}
		if taken {
			return fmt.Errorf("story %q already exists in iteration %q", story.Label, story.Iteration)
		}
		return tx.QueryRow(`INSERT INTO records (type, label, title, status, parent, position, created_at, updated_at, document)
			VALUES ('story', ?, ?, ?, ?,
				(SELECT COALESCE(MAX(position), 0) + 1 FROM records WHERE type = 'story' AND parent = ?),
				`+now+`, `+now+`, ?)
			RETURNING id, position, created_at, updated_at`,
			story.Label, story.Title, story.Status, iteration, iteration, string(document)).
			Scan(&story.ID, &story.Position, &story.CreatedAt, &story.UpdatedAt)
	})
	return story, err
}

type StoryLabels struct {
	Project   string
	Iteration string
	Label     string
}

func (w Workspace) ReadStory(labels StoryLabels) (Story, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Story{}, err
	}
	var story Story
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		story, err = findStory(tx, project.label, labels)
		return err
	})
	return story, err
}

func findStory(tx *sql.Tx, project string, labels StoryLabels) (Story, error) {
	iteration, err := findIteration(tx, project, labels.Iteration)
	if err != nil {
		return Story{}, err
	}
	story := Story{Iteration: labels.Iteration, Label: labels.Label}
	var startedAt, startedBy, closedAt sql.NullString
	var document string
	err = tx.QueryRow(`SELECT id, title, status, position, created_at, updated_at, closed_at,
			document ->> '$.started_at', document ->> '$.started_by', json_remove(document, '$.started_at', '$.started_by')
		FROM records WHERE type = 'story' AND parent = ? AND label = ?`, iteration, labels.Label).
		Scan(&story.ID, &story.Title, &story.Status, &story.Position, &story.CreatedAt, &story.UpdatedAt,
			&closedAt, &startedAt, &startedBy, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return Story{}, fmt.Errorf("story %q does not exist in iteration %q", labels.Label, labels.Iteration)
	}
	if err != nil {
		return Story{}, err
	}
	story.StartedAt, story.StartedBy, story.ClosedAt = startedAt.String, startedBy.String, closedAt.String
	return story, json.Unmarshal([]byte(document), &story.Document)
}

func findIteration(tx *sql.Tx, project, label string) (int64, error) {
	var iteration int64
	err := tx.QueryRow(`SELECT id FROM records WHERE type = 'iteration' AND label = ?`, label).Scan(&iteration)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("iteration %q does not exist in project %q", label, project)
	}
	return iteration, err
}
