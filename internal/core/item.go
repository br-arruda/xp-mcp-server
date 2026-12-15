package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type NewItem struct {
	Project   string
	Iteration string
	Label     string
	Title     string
	Document  map[string]any
}

type Item struct {
	ID        int64          `json:"id"`
	Type      string         `json:"type"`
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
	Version   string         `json:"version"`
}

// The version comes from what the item holds, rather than from a column, so that a database written
// before versions existed answers one without a migration. The position is left out because it is
// where the item sits, not what it holds: moving one item renumbers the others, and what other
// callers read of those must stay valid.
func (item Item) withVersion() (Item, error) {
	held := item
	held.Version, held.Position = "", 0
	content, err := json.Marshal(held)
	if err != nil {
		return Item{}, err
	}
	sum := sha256.Sum256(content)
	item.Version = hex.EncodeToString(sum[:8])
	return item, nil
}

func (w Workspace) CreateStory(request NewItem) (Item, error) {
	return w.createItem("story", request)
}

func (w Workspace) CreateSpike(request NewItem) (Item, error) {
	return w.createItem("spike", request)
}

var validateDocument = map[string]func(map[string]any) error{
	"story": ValidateStoryDocument,
	"spike": ValidateSpikeDocument,
}

const itemTypes = `('story', 'spike')`

func (w Workspace) createItem(itemType string, request NewItem) (Item, error) {
	if err := checkLabelAndTitle(itemType, request.Label, request.Title); err != nil {
		return Item{}, err
	}
	if err := validateDocument[itemType](request.Document); err != nil {
		return Item{}, err
	}
	document, err := json.Marshal(request.Document)
	if err != nil {
		return Item{}, err
	}
	project, err := w.chooseProject(request.Project)
	if err != nil {
		return Item{}, err
	}
	item := Item{
		Type: itemType, Iteration: request.Iteration, Label: request.Label, Title: request.Title,
		Status: statusPending, Document: request.Document,
	}
	err = writeInTransaction(project.database, func(tx *sql.Tx) error {
		iteration, err := findIteration(tx, project.label, item.Iteration)
		if err != nil {
			return err
		}
		if err := refuseTakenItemLabel(tx, item.Label); err != nil {
			return err
		}
		return tx.QueryRow(`INSERT INTO records (type, label, title, status, parent, position, created_at, updated_at, document)
			VALUES (?, ?, ?, ?, ?,
				(SELECT COALESCE(MAX(position), 0) + 1 FROM records WHERE type IN `+itemTypes+` AND parent = ?),
				`+now+`, `+now+`, ?)
			RETURNING id, position, created_at, updated_at`,
			item.Type, item.Label, item.Title, item.Status, iteration, iteration, string(document)).
			Scan(&item.ID, &item.Position, &item.CreatedAt, &item.UpdatedAt)
	})
	if err != nil {
		return Item{}, err
	}
	return item.withVersion()
}

func refuseTakenItemLabel(tx *sql.Tx, label string) error {
	var holder, iteration string
	err := tx.QueryRow(`SELECT item.type, iteration.label
		FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
		WHERE item.type IN `+itemTypes+` AND item.label = ?`, label).Scan(&holder, &iteration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s %q already exists in iteration %q", holder, label, iteration)
}

type ItemLabels struct {
	Project string
	Label   string
}

func (w Workspace) ReadItem(labels ItemLabels) (Item, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Item{}, err
	}
	var item Item
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels)
		return err
	})
	return item, err
}

func findItem(tx *sql.Tx, project string, labels ItemLabels) (Item, error) {
	item := Item{Label: labels.Label}
	var startedAt, startedBy, closedAt sql.NullString
	var document string
	err := tx.QueryRow(`SELECT item.id, item.type, iteration.label, item.title, item.status, item.position,
			item.created_at, item.updated_at, item.closed_at,
			item.document ->> '$.started_at', item.document ->> '$.started_by',
			json_remove(item.document, '$.started_at', '$.started_by')
		FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
		WHERE item.type IN `+itemTypes+` AND item.label = ?`, labels.Label).
		Scan(&item.ID, &item.Type, &item.Iteration, &item.Title, &item.Status, &item.Position,
			&item.CreatedAt, &item.UpdatedAt, &closedAt, &startedAt, &startedBy, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, fmt.Errorf("story or spike %q does not exist in project %q", labels.Label, project)
	}
	if err != nil {
		return Item{}, err
	}
	item.StartedAt, item.StartedBy, item.ClosedAt = startedAt.String, startedBy.String, closedAt.String
	if err := json.Unmarshal([]byte(document), &item.Document); err != nil {
		return Item{}, err
	}
	return item.withVersion()
}

func findIteration(tx *sql.Tx, project, label string) (int64, error) {
	var iteration int64
	err := tx.QueryRow(`SELECT id FROM records WHERE type = 'iteration' AND label = ?`, label).Scan(&iteration)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("iteration %q does not exist in project %q", label, project)
	}
	return iteration, err
}
