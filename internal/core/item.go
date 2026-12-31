package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strconv"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const StoryPointScale = "1, 2, 3, 5, 8, 13 or 21"

var StoryPoints = []int{1, 2, 3, 5, 8, 13, 21}

type Item struct {
	Project string `json:"project,omitempty"`
	Number  int    `json:"number"`
	Type    string `json:"type"`
	// Nothing in the backlog, and so in every answer.
	Iteration int    `json:"iteration,omitempty"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Priority  string `json:"priority,omitempty"`
	// Only of an open item.
	NeedsRefinement bool     `json:"needs_refinement,omitempty"`
	DependsOn       []int    `json:"depends_on,omitempty"`
	Points          int      `json:"points,omitempty"`
	TimeBox         string   `json:"time_box,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	Origin          string   `json:"origin,omitempty"`
	// Those that it touches, each with its host.
	Repositories []string `json:"repositories,omitempty"`
	CreatedAt    string   `json:"created_at,omitempty"`
	UpdatedAt    string   `json:"updated_at,omitempty"`
	StartedAt    string   `json:"started_at,omitempty"`
	StartedOn    string   `json:"started_on,omitempty"`
	StartedBy    string   `json:"started_by,omitempty"`
	records.Holder
	// What an open item waits for outside the records, and since when.
	Blocked            string `json:"blocked,omitempty"`
	BlockedAt          string `json:"blocked_at,omitempty"`
	ClosedAt           string `json:"closed_at,omitempty"`
	DiscardReason      string `json:"discard_reason,omitempty"`
	AcceptanceCriteria string `json:"acceptance_criteria,omitempty"`
	Evidence           string `json:"evidence,omitempty"`
	Uncertainties      string `json:"uncertainties,omitempty"`
	Findings           string `json:"findings,omitempty"`
	// The word none when there were none.
	Decisions string `json:"decisions,omitempty"`
	Result    string `json:"result,omitempty"`

	// Where the code of a spike is, when it has any.
	Code *SpikeCode `json:"code,omitempty"`

	StatusBeforeDeletion string `json:"status_before_deletion,omitempty"`
	DeletedAt            string `json:"deleted_at,omitempty"`

	// What it depends on and is not done, while it is open.
	Needs []int `json:"needs,omitempty"`
	// Only the answer to its start has them.
	Warning   string `json:"warning,omitempty"`
	TakenFrom string `json:"taken_from,omitempty"`
	// Only of a bug or an insane item, when it starts and when it is closed after that: what is in progress on this host besides it.
	ToResume string `json:"to_resume,omitempty"`
	// Only the answer to its creation in the backlog has it, for who asked for no iteration.
	ToPlan string `json:"to_plan,omitempty"`

	Path     string   `json:"path"`
	Problems []string `json:"problems,omitempty"`
	Version  string   `json:"version"`

	// All the text of the file, which only the command line prints: an assistant asks for it apart.
	Sections []Section `json:"-"`
	// There may be sections that could not be read.
	IsUnreadable bool `json:"-"`
}

// What an item needs is left out of the version, because it comes from the others: what was read of this
// one stays valid when one of them is done. The prose outside the sections is left out too: it has a
// version of its own, that of the text; and so is the code beside the report, which is written apart. The project is not
// something of the item that changes.
func versionOfItem(item Item) (string, error) {
	item.Project, item.Version, item.Path, item.Problems, item.Needs = "", "", "", nil, nil
	if item.Code != nil && item.Code.Commit == "" {
		item.Code = nil
	}
	content, err := json.Marshal(item)
	return versionOf(content), err
}

func versionOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:8])
}

func (w Workspace) answerItem(project records.Project, held records.Item) (Item, error) {
	item := Item{
		Project: project.Label,
		Number:  held.Number, Type: held.Type, Iteration: held.Iteration, Title: held.Title, Status: held.Status,
		Priority: held.Priority, DependsOn: held.DependsOn, NeedsRefinement: held.IsToRefine(),
		Points: held.Points, TimeBox: held.TimeBox, Tags: held.Tags, Origin: held.Origin, Repositories: held.Repositories,
		CreatedAt: held.CreatedAt, UpdatedAt: held.UpdatedAt, StartedAt: held.StartedAt, StartedBy: held.StartedBy,
		ClosedAt: held.ClosedAt, DiscardReason: held.DiscardReason, AcceptanceCriteria: held.AcceptanceCriteria,
		Evidence: held.Evidence, Uncertainties: held.Uncertainties, Findings: held.Findings, Decisions: held.Decisions, Result: held.Result,
		StatusBeforeDeletion: held.StatusBeforeDeletion, DeletedAt: held.DeletedAt,
		Needs: planOf(project).needs(held), Code: w.codeOf(project, held),
		Path: w.pathOf(held.Path), Problems: w.problems(concerning(project.ToCorrect(), ofNumber(project, held.Number))),
	}
	item.Sections, item.IsUnreadable = sectionsOfItem(project, held)
	// Where it was started matters to who wants to know what is taken now.
	if held.Status == statusInProgress {
		item.StartedOn, item.Holder = held.StartedOn, held.Holder
	}
	if held.IsBlocked() {
		item.Blocked, item.BlockedAt = held.Blocked, held.BlockedAt
	}
	version, err := versionOfItem(item)
	item.Version = version
	return item, err
}

// Two files with one number are both in question, and only one of them carries the problem.
func ofNumber(project records.Project, number int) func(string) bool {
	var paths []string
	for _, item := range allItems(project) {
		if item.Number == number {
			paths = append(paths, item.Path)
		}
	}
	return func(path string) bool { return slices.Contains(paths, path) }
}

func allItems(project records.Project) []records.Item { return project.Items() }

// ItemName names one story, spike or bug by its number; the type may be left out, because the number is
// of one item in the whole project.
type ItemName struct {
	Project string
	Number  string
	Type    string
}

func (w Workspace) ReadItem(name ItemName) (item Item, err error) {
	err = w.read(name.Project, func(project records.Project, _ fs.FS) error {
		held, err := findItem(project, name)
		if err != nil {
			return err
		}
		item, err = w.answerItem(project, held)
		return err
	})
	return item, err
}

func findItem(project records.Project, name ItemName) (records.Item, error) {
	item, err := findItemEvenDeleted(project, name)
	if err == nil && item.Status == statusDeleted {
		return records.Item{}, deletedNumber(item.Number)
	}
	return item, err
}

func findItemEvenDeleted(project records.Project, name ItemName) (records.Item, error) {
	number, ofLetter, err := parseItemNumber(name.Number)
	if err != nil {
		return records.Item{}, err
	}
	for _, item := range allItems(project) {
		if item.Number != number {
			continue
		}
		for _, given := range []string{name.Type, ofLetter} {
			if given != "" && given != item.Type {
				return records.Item{}, fmt.Errorf("%d is a %s, not a %s", number, item.Type, given)
			}
		}
		return item, nil
	}
	return records.Item{}, fmt.Errorf("story, spike or bug %d does not exist in project %q%s", number, project.Label, perhapsBroken(project))
}

// The record looked for may be one whose name is wrong, which is a problem and no record.
func perhapsBroken(project records.Project) string {
	if len(project.Problems) == 0 {
		return ""
	}
	return "; some records of it could not be read, and the backlog says which"
}

func deletedNumber(number int) error {
	return fmt.Errorf(`%d is the number of a deleted story, spike or bug; only a person recovers it, at the command line, with "xp recover"`, number)
}

type itemFinder func(records.Project, ItemName) (records.Item, error)

func (w Workspace) writeItem(name ItemName, names named, find itemFinder, plan func(*draft, records.Item) error) (item Item, err error) {
	names.items = append(names.items, name.Number)
	err = w.write(name.Project, names, func(d *draft) error {
		held, err := find(d.project, name)
		if err != nil {
			return err
		}
		if err := broken(d.project, ofNumber(d.project, held.Number)); err != nil {
			return err
		}
		return plan(d, held)
	}, func(project records.Project, now newNumbers) (err error) {
		item, err = w.answerNow(project, now, name)
		return err
	})
	return item, err
}

// answerNow answers an item that was just written, which may have another number since the join that followed.
func (w Workspace) answerNow(project records.Project, now newNumbers, written ItemName) (Item, error) {
	number, _, err := parseItemNumber(written.Number)
	if err != nil {
		return Item{}, err
	}
	held, err := findItemEvenDeleted(project, ItemName{Number: strconv.Itoa(now.ofItem(number)), Type: written.Type})
	if err != nil {
		return Item{}, err
	}
	return w.answerItem(project, held)
}

func (w Workspace) refuseStale(d *draft, held records.Item, read string) error {
	current, err := w.answerItem(d.project, held)
	if err != nil || current.Version == read {
		return err
	}
	content, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return fmt.Errorf("%s %d changed since version %s was read, and nothing was changed; merge your change "+
		"into the %s as it is now, below, and try again with its version:\n%s",
		held.Type, held.Number, read, held.Type, content)
}
