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
	Text      *TextPlace     `json:"text,omitempty"`
	Version   string         `json:"version"`

	StatusBeforeDeletion string `json:"status_before_deletion,omitempty"`
	DeletedAt            string `json:"deleted_at,omitempty"`
}

// The version comes from what the item holds, rather than from a column, so that a database written
// before versions existed answers one without a migration. The position is left out because it is
// where the item sits, not what it holds: moving one item renumbers the others, and what other
// callers read of those must stay valid. The place of the text is left out too, so that writing the
// text never makes a read of the item stale.
func (item Item) withVersion() (Item, error) {
	held := item
	held.Version, held.Position, held.Text = "", 0, nil
	content, err := json.Marshal(held)
	if err != nil {
		return Item{}, err
	}
	item.Version = versionOf(content)
	return item, nil
}

func versionOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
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
	if err := refuseLabelOrTypeInDocument(itemType, request.Document); err != nil {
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
		iteration, err := findOpenIteration(tx, project.label, item.Iteration, onlyToAnOpenIteration)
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

// The edit refuses a document carrying either field, so an item created with one could never be
// edited in the editor, which sends the whole document back.
func refuseLabelOrTypeInDocument(itemType string, document map[string]any) error {
	if _, given := document["label"]; given {
		return fmt.Errorf(`the %s field "label" is not part of its document; the label of a %s is given apart and never changes`,
			itemType, itemType)
	}
	if _, given := document["type"]; given {
		return fmt.Errorf(`the %s field "type" is not part of its document; a %s is created as a %s and never changes type`,
			itemType, itemType, itemType)
	}
	return nil
}

func refuseTakenItemLabel(tx *sql.Tx, label string) error {
	var holder, status, iteration string
	err := tx.QueryRow(`SELECT item.type, item.status, iteration.label
		FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
		WHERE item.type IN `+itemTypes+` AND item.label = ?`, label).Scan(&holder, &status, &iteration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == statusDeleted {
		return deletedLabel(label)
	}
	return fmt.Errorf("%s %q already exists in iteration %q", holder, label, iteration)
}

// The type may be left out, because one label names one story or spike in the whole project.
type ItemLabels struct {
	Project string
	Label   string
	Type    string
}

func (w Workspace) ReadItem(labels ItemLabels) (Item, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Item{}, err
	}
	var item Item
	err = readFrom(project.database, func(tx *sql.Tx) (err error) {
		item, err = findItem(tx, project.label, labels.Label)
		if err != nil {
			return err
		}
		return item.refuseOtherType(labels.Type)
	})
	return item, err
}

func findItem(tx *sql.Tx, project, label string) (Item, error) {
	item, err := findItemEvenDeleted(tx, project, label)
	if err != nil {
		return Item{}, err
	}
	if item.Status == statusDeleted {
		return Item{}, deletedLabel(item.Label)
	}
	return item, nil
}

// The item is read back even when deleted, because deleting it is one of the writes.
func (w Workspace) writeItem(labels ItemLabels, find func(tx *sql.Tx, project, label string) (Item, error),
	write func(tx *sql.Tx, project projectEntry, item Item) error) (Item, error) {
	project, err := w.chooseProject(labels.Project)
	if err != nil {
		return Item{}, err
	}
	var item Item
	err = writeInTransaction(project.database, func(tx *sql.Tx) (err error) {
		item, err = find(tx, project.label, labels.Label)
		if err != nil {
			return err
		}
		if err := item.refuseOtherType(labels.Type); err != nil {
			return err
		}
		if err := write(tx, project, item); err != nil {
			return err
		}
		item, err = findItemEvenDeleted(tx, project.label, labels.Label)
		return err
	})
	return item, err
}

func (item Item) refuseOtherType(given string) error {
	if given != "" && given != item.Type {
		return fmt.Errorf("%q is a %s, not a %s", item.Label, item.Type, given)
	}
	return nil
}

func deletedLabel(label string) error {
	return fmt.Errorf(`%q is the label of a deleted story or spike; only a person recovers it, at the command line, with "xp recover"`, label)
}

func findItemEvenDeleted(tx *sql.Tx, project, label string) (Item, error) {
	item := Item{Label: label}
	var startedAt, startedBy, closedAt, statusBeforeDeletion, deletedAt, text sql.NullString
	var document string
	err := tx.QueryRow(`SELECT item.id, item.type, iteration.label, item.title, item.status, item.position,
			item.created_at, item.updated_at, item.closed_at,
			item.document ->> '$.started_at', item.document ->> '$.started_by',
			item.document ->> '$.status_before_deletion', item.document ->> '$.deleted_at', item.document -> '$.text',
			json_remove(item.document, '$.started_at', '$.started_by', '$.status_before_deletion', '$.deleted_at', '$.text')
		FROM records AS item JOIN records AS iteration ON iteration.id = item.parent
		WHERE item.type IN `+itemTypes+` AND item.label = ?`, label).
		Scan(&item.ID, &item.Type, &item.Iteration, &item.Title, &item.Status, &item.Position,
			&item.CreatedAt, &item.UpdatedAt, &closedAt, &startedAt, &startedBy, &statusBeforeDeletion, &deletedAt, &text, &document)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, fmt.Errorf("story or spike %q does not exist in project %q", label, project)
	}
	if err != nil {
		return Item{}, err
	}
	item.StartedAt, item.StartedBy, item.ClosedAt = startedAt.String, startedBy.String, closedAt.String
	item.StatusBeforeDeletion, item.DeletedAt = statusBeforeDeletion.String, deletedAt.String
	if err := json.Unmarshal([]byte(document), &item.Document); err != nil {
		return Item{}, err
	}
	if item.Text, err = textPlace(text); err != nil {
		return Item{}, err
	}
	return item.withVersion()
}
