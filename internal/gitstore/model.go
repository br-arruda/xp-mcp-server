package gitstore

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var lastModel = records.LastModel

// Model answers the version of the model of the records here, or none when they do not say it yet.
func (s Store) Model() (records.ModelMark, error) { return s.unlocked().model() }

func (w writer) model() (records.ModelMark, error) {
	w = w.whole()
	there, err := w.look(records.ModelFile)
	if err != nil {
		return records.ModelMark{}, err
	}
	if there.mode != "" {
		return w.readModel(there)
	}
	if !w.Exists() {
		return records.ModelMark{}, nil
	}
	files, err := w.run(nil, "ls-files", "--cached", "--others", "-z")
	return modelWithNoMark(files), err
}

func modelWithNoMark(files string) records.ModelMark {
	if slices.ContainsFunc(split(files), records.IsProjectOfBefore) {
		return records.FirstModel
	}
	return records.ModelMark{}
}

func (w writer) readModel(there content) (records.ModelMark, error) {
	if !strings.HasPrefix(there.mode, "100") {
		return records.ModelMark{}, fmt.Errorf("%s is not a file; put in its place a file with the number of the model of the records", w.modelPath())
	}
	mark, err := records.ReadModel(there.text)
	if err != nil {
		return mark, fmt.Errorf("%s: %w", w.modelPath(), err)
	}
	return mark, nil
}

func (w writer) modelPath() string { return filepath.Join(w.root, records.ModelFile) }

// modelAt answers the version of the model of the records in a commit.
func (w writer) modelAt(commit string) (records.ModelMark, error) {
	w = w.whole()
	listed, err := w.run(nil, "ls-tree", "-z", commit, "--", records.ModelFile)
	if err != nil {
		return records.ModelMark{}, err
	}
	if listed == "" {
		files, err := w.run(nil, "ls-tree", "-r", "-z", "--name-only", commit)
		return modelWithNoMark(files), err
	}
	mode, _, _ := strings.Cut(listed, " ")
	text, err := w.run(nil, "cat-file", "blob", commit+":"+records.ModelFile)
	if err != nil {
		return records.ModelMark{}, err
	}
	return w.readModel(content{mode: mode, text: []byte(text)})
}

// refuseModelOfBefore is for a read, which would show the records as if there were none. What the file of the model has
// wrong stops only a write.
func (s Store) refuseModelOfBefore() error {
	if here, err := s.Model(); err == nil && here.IsBefore(lastModel) {
		return s.unlocked().otherThanKnown(here)
	}
	return nil
}

// refuseOtherModel looks also at what came from the remote, since this host would only write what it cannot join.
func (w writer) refuseOtherModel() error {
	here, err := w.model()
	if err != nil {
		return err
	}
	if err := w.otherThanKnown(here); err != nil {
		return err
	}
	at, err := w.whole().ends()
	if err != nil || at.tip == "" {
		return err
	}
	there, err := w.modelAt(at.tip)
	if err != nil {
		return err
	}
	refused := w.otherThanKnown(there)
	if refused == nil {
		return nil
	}
	// The records here may be those of the remote after they passed to this model.
	if behind, err := w.count(at.head, at.tip); err != nil || behind == 0 {
		return err
	}
	return refused
}

func (w writer) otherThanKnown(models ...records.ModelMark) error {
	for _, mark := range models {
		if mark.Version > lastModel || mark.IsBefore(lastModel) {
			return records.OtherModel{Records: mark, Root: w.root, Known: lastModel}
		}
	}
	return nil
}

// refuseJoinOfOtherModel lets the records of another model only arrive: joined with what waits here, they would be
// written by this xp.
func (w writer) refuseJoinOfOtherModel(at position) error {
	if at.ahead == 0 {
		return nil
	}
	here, err := w.model()
	if err != nil {
		return err
	}
	there, err := w.modelAt(at.tip)
	if err != nil {
		return err
	}
	return w.otherThanKnown(here, there)
}

// raiseModel writes the model that the change uses, when it is later than the one of the records, and answers the path
// that the commit takes and what the file has, or nothing.
func (w writer) raiseModel(wanted records.ModelMark) (path string, model content, undo func() error, err error) {
	whole := w.whole()
	there, err := whole.look(records.ModelFile)
	if err != nil {
		return "", content{}, nil, err
	}
	var now records.ModelMark
	if there.mode != "" {
		if now, err = w.readModel(there); err != nil {
			return "", content{}, nil, err
		}
	}
	// Git takes every path from the folder of the records, and the model is above it.
	fromFolder, err := filepath.Rel(w.Path(), w.modelPath())
	if err != nil {
		return "", content{}, nil, err
	}
	path = filepath.ToSlash(fromFolder)
	if wanted.Version <= now.Version {
		needed, err := w.needsModelByHand(wanted)
		if err != nil || !needed {
			return "", content{}, nil, err
		}
		return path, there, func() error { return nil }, nil
	}
	changed, err := whole.status("--", records.ModelFile)
	if err != nil {
		return "", content{}, nil, err
	}
	if len(changed) > 0 {
		return "", content{}, nil, fmt.Errorf("%s has a change by hand that xp would write over, so nothing was changed; commit it with git, or undo it, and try again", w.modelPath())
	}
	raised := content{mode: "100644", text: wanted.Content()}
	if err := whole.put(records.ModelFile, there, raised); err != nil {
		return "", content{}, nil, err
	}
	return path, raised, func() error { return unlessChanged(whole.put(records.ModelFile, raised, there)) }, nil
}

// needsModelByHand answers whether the person wrote the file of the model that the change needs, and did not commit it.
// What was seen as the write began tells it, with no more starts of git.
func (w writer) needsModelByHand(wanted records.ModelMark) (bool, error) {
	if !slices.ContainsFunc(w.sight.entries, func(entry uncommitted) bool { return entry.file == records.ModelFile }) {
		return false, nil
	}
	committed, err := w.modelAt("HEAD")
	return committed.Version < wanted.Version, err
}

// commitWithModel commits what was changed by hand, with the model of this xp when it is later than the one of the records.
func (w writer) commitWithModel(paths []string, message string) error {
	raised, model, undo, err := w.raiseModel(records.ModelMark{Version: records.LastModel, Release: w.release})
	if err != nil {
		return err
	}
	if raised == "" {
		return w.commit(paths, message)
	}
	if w.takesFrom != "" {
		apart := w.whole()
		apart.root = w.takesFrom
		err = apart.lay(records.ModelFile, model)
	}
	if err == nil {
		err = w.runOn([]string{raised}, "add", "--force")
	}
	if err == nil {
		err = w.commit(append(slices.Clone(paths), raised), message)
	}
	if err != nil {
		return errors.Join(err, undo(), w.runOn([]string{raised}, "reset", "--quiet"))
	}
	return nil
}

// OtherModel says, as a write would refuse, that the records are of a model that this xp does not write, or that the file
// of the model cannot be read.
func (s Store) OtherModel() error {
	if !s.Exists() {
		return nil
	}
	return s.unlocked().refuseOtherModel()
}
