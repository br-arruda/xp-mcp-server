package core

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// draft gathers what one write changes in the records it read.
type draft struct {
	project   records.Project
	tree      fs.FS
	change    gitstore.Change
	workspace Workspace
}

// The log is read by iteration, and searched by the name of an item.
func (d *draft) says(file, what string) {
	about, item := d.project.Label, records.NameOf(file)
	if number := records.IterationAt(file); number > 0 {
		about += " " + records.PlaceOf(number)
	} else if item != "" {
		about += " " + records.PlaceOf(d.iterationOf(file))
	}
	d.change.Message = about + ": " + strings.TrimSpace(item+" "+what)
}

// iterationOf answers where the item of a file is once the draft is written.
func (d *draft) iterationOf(file string) int {
	for _, changed := range d.change.Files {
		if changed.Path == file {
			return iterationIn(changed.Content)
		}
	}
	for _, item := range allItems(d.project) {
		if item.Path == file {
			return item.Iteration
		}
	}
	return 0
}

func iterationIn(item []byte) int { return records.Project{}.ItemWith(records.Item{}, item).Iteration }

func (d *draft) edit(file string, edits ...records.Edit) error {
	if err := d.refuseBroken(file); err != nil {
		return err
	}
	content, err := fs.ReadFile(d.tree, file)
	if err != nil {
		return err
	}
	changed, err := d.project.Change(file, content, edits...)
	if err != nil {
		return ofWhatWasGiven(err)
	}
	for _, held := range allItems(d.project) {
		if held.Path == file {
			if err := d.refuseNoPermalink(held, d.project.ItemWith(held, changed), ""); err != nil {
				return err
			}
		}
	}
	d.change.Files = append(d.change.Files, records.File{Path: file, Content: changed})
	return nil
}

// NotAccepted is what is wrong in what was given, so who gave it can correct it. The line is the one in the
// file that was given whole, and there is none when only a part of a file was.
type NotAccepted []records.Problem

func (n NotAccepted) Error() string {
	texts := make([]string, len(n))
	for i, problem := range n {
		if problem.Line > 0 {
			texts[i] = fmt.Sprintf("line %d: ", problem.Line)
		}
		texts[i] += problem.Text
	}
	return strings.Join(texts, "\n")
}

// Below answers the same with as many lines above the file.
func (n NotAccepted) Below(lines int) NotAccepted {
	moved := slices.Clone(n)
	for i := range moved {
		if moved[i].Line > 0 {
			moved[i].Line += lines
		}
	}
	return moved
}

// What was given is in no file yet, so a place in one would only mislead.
func ofWhatWasGiven(err error) error {
	refusals := []error{err}
	if several, joined := err.(interface{ Unwrap() []error }); joined {
		refusals = several.Unwrap()
	}
	var refused NotAccepted
	for _, one := range refusals {
		problem, isProblem := errors.AsType[records.Problem](one)
		if !isProblem {
			return err
		}
		refused = append(refused, records.Problem{Text: problem.Text})
	}
	return refused
}

func (d *draft) refuseBroken(file string) error {
	return broken(d.project, func(path string) bool { return path == file })
}

// An iteration in a file with almost its name is read, but no change by hand of it is committed, so nothing is
// written there.
func (d *draft) refuseBrokenPlaces() error {
	for _, file := range d.change.Paths() {
		if err := broken(d.project, func(path string) bool { return inFolder(path)(file) }); err != nil {
			return err
		}
	}
	return nil
}

func broken(project records.Project, concerns func(path string) bool) error {
	found := concerning(project.Problems, concerns)
	if len(found) == 0 {
		return nil
	}
	return mustBeCorrected(found)
}

// mustBeCorrected refuses a write until a person corrects the records by hand.
type mustBeCorrected []records.Problem

func (m mustBeCorrected) Error() string {
	texts := []string{"nothing was changed, because a record has to be corrected by hand first:"}
	for _, problem := range m {
		texts = append(texts, problem.Error())
	}
	return strings.Join(texts, "\n")
}

func concerning(found []records.Problem, concerns func(path string) bool) []records.Problem {
	return slices.DeleteFunc(slices.Clone(found), func(p records.Problem) bool { return !concerns(p.Path) })
}

func inFolder(folder string) func(string) bool {
	return func(path string) bool { return path == folder || strings.HasPrefix(path, folder+"/") }
}

func now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
