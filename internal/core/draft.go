package core

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// draft gathers what one write changes in the records it read.
type draft struct {
	project records.Project
	tree    fs.FS
	change  gitstore.Change
}

// The log is read by iteration, and searched by the name of an item.
func (d *draft) says(file, what string) {
	iteration, item := records.Place(file)
	about := strings.TrimSpace(d.project.Label + " " + iteration)
	d.change.Message = about + ": " + strings.TrimSpace(item+" "+what)
}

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
	d.change.Files = append(d.change.Files, records.File{Path: file, Content: changed})
	return nil
}

// What was given is in no file yet, so a place in one would only mislead.
func ofWhatWasGiven(err error) error {
	if several, joined := err.(interface{ Unwrap() []error }); joined {
		var refusals []error
		for _, one := range several.Unwrap() {
			refusals = append(refusals, ofWhatWasGiven(one))
		}
		return errors.Join(refusals...)
	}
	if problem, isProblem := errors.AsType[records.Problem](err); isProblem {
		return errors.New(problem.Text)
	}
	return err
}

func (d *draft) refuseBroken(file string) error {
	return broken(d.project, func(path string) bool { return path == file })
}

// What is in a folder with almost the name of an iteration is read, but no change by hand of it is
// committed, so nothing is written there.
func (d *draft) refuseBrokenPlaces() error {
	for _, file := range d.change.Paths() {
		if err := broken(d.project, func(path string) bool { return inFolder(path)(file) }); err != nil {
			return err
		}
	}
	return nil
}

func broken(project records.Project, concerns func(path string) bool) error {
	found := problemsOf(project, concerns)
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

func problemsOf(project records.Project, concerns func(path string) bool) []records.Problem {
	return slices.DeleteFunc(slices.Clone(project.Problems), func(p records.Problem) bool { return !concerns(p.Path) })
}

func inFolder(folder string) func(string) bool {
	return func(path string) bool { return path == folder || strings.HasPrefix(path, folder+"/") }
}

func now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
