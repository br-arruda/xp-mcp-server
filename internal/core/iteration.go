package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type NewIteration struct {
	Project string
	Title   string
}

type Iteration struct {
	// Left out in a list, which says it once.
	Project   string `json:"project,omitempty"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at,omitempty"`
	ClosedAt  string `json:"closed_at,omitempty"`
	Ending    string `json:"ending,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Path      string `json:"path"`
}

func (w Workspace) answerIteration(project string, held records.Iteration) Iteration {
	return Iteration{
		Project: project, Number: held.Number, Title: held.Title, Status: held.Status, CreatedAt: held.CreatedAt, ClosedAt: held.ClosedAt,
		Ending: held.Ending, Reason: held.Reason, Path: w.pathOf(held.Path),
	}
}

func (w Workspace) CreateIteration(request NewIteration) (iteration Iteration, err error) {
	if err := refuseNoTitle(request.Title); err != nil {
		return Iteration{}, err
	}
	var created records.File
	err = w.write(request.Project, named{}, func(d *draft) error {
		if created, err = d.project.NewIteration(records.NewIteration{Title: request.Title, CreatedAt: now()}); err != nil {
			return ofWhatWasGiven(err)
		}
		d.change.Files = append(d.change.Files, created)
		d.says(created.Path, "created")
		return nil
	}, func(project records.Project, now newNumbers) error {
		n := slices.IndexFunc(project.Iterations, func(held records.Iteration) bool {
			return held.Path == created.Path && iteration.Number == 0 || iteration.Number != 0 && held.Number == now.ofIteration(iteration.Number)
		})
		if n >= 0 {
			iteration = w.answerIteration(project.Label, project.Iterations[n])
		}
		return nil
	})
	return iteration, err
}

func refuseNoTitle(title string) error {
	if title == "" {
		return MissingField{recordType: iterationType, field: "title"}
	}
	return nil
}

type IterationChange struct {
	Project string
	Number  string
	Title   string
}

func (w Workspace) ChangeIteration(change IterationChange) (iteration Iteration, err error) {
	number, err := parseIterationNumber(change.Number)
	if err != nil {
		return Iteration{}, err
	}
	if err := refuseNoTitle(change.Title); err != nil {
		return Iteration{}, err
	}
	err = w.write(change.Project, named{iterations: []string{change.Number}}, func(d *draft) error {
		held, err := findOpenIteration(d.project, number, "only the text of a closed iteration still changes")
		if err != nil {
			return err
		}
		d.says(held.Path, "title changed")
		return d.edit(held.Path, records.SetTitle(change.Title), records.SetField("updated_at", now()))
	}, func(project records.Project, now newNumbers) error {
		held, err := findIteration(project, now.ofIteration(number))
		iteration = w.answerIteration(project.Label, held)
		return err
	})
	return iteration, err
}

const onlyToAnOpenIteration = "a story, spike or bug goes only to an open iteration"

func findIteration(project records.Project, number int) (records.Iteration, error) {
	n := slices.IndexFunc(project.Iterations, func(iteration records.Iteration) bool { return iteration.Number == number })
	if n < 0 {
		return records.Iteration{}, fmt.Errorf("iteration %d does not exist in project %q%s", number, project.Label, perhapsBroken(project))
	}
	return project.Iterations[n], nil
}

func findOpenIteration(project records.Project, number int, refusal string) (records.Iteration, error) {
	iteration, err := findIteration(project, number)
	if err != nil {
		return records.Iteration{}, err
	}
	if iteration.Status == statusClosed {
		return records.Iteration{}, fmt.Errorf("iteration %d is closed since %s; %s", number, LocalTime(iteration.ClosedAt), refusal)
	}
	return iteration, broken(project, func(path string) bool { return path == iteration.Path })
}

// refuseNotOpen is for where an item goes, which with 0 is the backlog.
func refuseNotOpen(project records.Project, iteration int) error {
	if iteration == 0 {
		return nil
	}
	_, err := findOpenIteration(project, iteration, onlyToAnOpenIteration)
	return err
}

// mayBeOf answers of which files a problem may hide something of the iteration. An item whose iteration cannot be read,
// or whose file has almost its name, may be of any.
func mayBeOf(project records.Project, iteration records.Iteration) func(string) bool {
	others := []string{project.Path}
	for _, other := range project.Iterations {
		if other.Number != iteration.Number {
			others = append(others, other.Path)
		}
	}
	for _, item := range allItems(project) {
		if item.Iteration != iteration.Number && !item.IsIterationUntold() {
			others = append(others, item.Path)
		}
	}
	return func(path string) bool { return !slices.Contains(others, path) }
}

type IterationClosing struct {
	Project string
	Number  string
	Reason  string
}

const (
	endingFinished = "finished"
	endingEnded    = "ended"
)

func (w Workspace) CloseIteration(closing IterationClosing) (iteration Iteration, err error) {
	number, err := parseIterationNumber(closing.Number)
	if err != nil {
		return Iteration{}, err
	}
	err = w.write(closing.Project, named{iterations: []string{closing.Number}}, func(d *draft) error {
		held, err := findOpenIteration(d.project, number, "a closed iteration never reopens")
		if err != nil {
			return err
		}
		// A record of it that cannot be read may be of an item that is still open.
		if err := broken(d.project, mayBeOf(d.project, held)); err != nil {
			return err
		}
		if err := refuseOpenItems(held); err != nil {
			return err
		}
		ending, err := endingOf(held, closing.Reason)
		if err != nil {
			return err
		}
		at := now()
		edits := []records.Edit{
			records.SetField("status", statusClosed), records.SetField("updated_at", at),
			records.SetField("closed_at", at), records.SetField("ending", ending),
		}
		if closing.Reason != "" {
			edits = append(edits, records.SetField("reason", closing.Reason))
		}
		d.says(held.Path, "closed")
		return d.edit(held.Path, edits...)
	}, func(project records.Project, now newNumbers) error {
		held, err := findIteration(project, now.ofIteration(number))
		iteration = w.answerIteration(project.Label, held)
		return err
	})
	return iteration, err
}

func refuseOpenItems(iteration records.Iteration) error {
	var open []string
	for _, item := range iteration.Items {
		if item.IsOpen() {
			why := ""
			if item.IsBlocked() {
				why = ", blocked: " + BlockInWords(item.Blocked, item.BlockedAt)
			}
			open = append(open, fmt.Sprintf("%s %d (%s%s)", item.Type, item.Number, item.Status, why))
		}
	}
	if len(open) == 0 {
		return nil
	}
	return fmt.Errorf("iteration %d still has open items: %s; it closes only when each is done or discarded",
		iteration.Number, strings.Join(open, ", "))
}

func endingOf(iteration records.Iteration, reason string) (string, error) {
	discarded := slices.ContainsFunc(iteration.Items, func(item records.Item) bool { return item.Status == statusDiscarded })
	switch {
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
