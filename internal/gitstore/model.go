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

// Model answers the version of the model of the records here.
func (s Store) Model() (records.ModelMark, error) { return s.unlocked().model() }

func (w writer) model() (records.ModelMark, error) {
	there, err := w.whole().look(records.ModelFile)
	if err != nil || there.mode == "" {
		return records.FirstModel, err
	}
	return w.readModel(there)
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
	if err != nil || listed == "" {
		return records.FirstModel, err
	}
	mode, _, _ := strings.Cut(listed, " ")
	text, err := w.run(nil, "cat-file", "blob", commit+":"+records.ModelFile)
	if err != nil {
		return records.ModelMark{}, err
	}
	return w.readModel(content{mode: mode, text: []byte(text)})
}

// refuseLaterModel looks also at what came from the remote, since this host would only write what it cannot join.
func (w writer) refuseLaterModel() error {
	here, err := w.model()
	if err != nil {
		return err
	}
	at, err := w.whole().ends()
	if err != nil {
		return err
	}
	there := records.FirstModel
	if at.tip != "" {
		if there, err = w.modelAt(at.tip); err != nil {
			return err
		}
	}
	return w.laterThanKnown(here, there)
}

func (w writer) laterThanKnown(models ...records.ModelMark) error {
	for _, mark := range models {
		if mark.Version > lastModel {
			return records.Newer{Records: mark, Root: w.root, Known: lastModel}
		}
	}
	return nil
}

// refuseJoinOfLaterModel lets the records of a later model only arrive: joined with what waits here, they would be
// written by this xp.
func (w writer) refuseJoinOfLaterModel(at position) error {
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
	return w.laterThanKnown(here, there)
}

// raiseModel writes the model that the change uses, when it is later than the one of the records, and answers the path
// that the commit takes and what the file has, or nothing.
func (w writer) raiseModel(wanted records.ModelMark) (path string, model content, undo func() error, err error) {
	whole := w.whole()
	there, err := whole.look(records.ModelFile)
	if err != nil {
		return "", content{}, nil, err
	}
	now := records.FirstModel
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

// modelOf answers the model that the files of items among the paths use, of which the numbers given had a theme.
func modelOf(read records.Project, paths []string, hadTheme map[int]bool) int {
	var items []records.Item
	version := records.FirstModel.Version
	if slices.Contains(paths, read.Path) {
		version = read.Settings.Model()
	}
	for _, iteration := range read.Iterations {
		for _, item := range iteration.Items {
			if !slices.Contains(paths, item.Path) {
				continue
			}
			items = append(items, item)
			if hadTheme[item.Number] && item.Theme == "" {
				version = max(version, records.ModelWithoutThemes)
			}
		}
	}
	return max(version, records.ModelOf(items...))
}

// themesInHead answers the numbers of the items that have a theme in the last commit, of those that the paths name there.
func (w writer) themesInHead(read records.Project, paths []string) (map[int]bool, error) {
	paths = slices.DeleteFunc(slices.Clone(paths), func(file string) bool {
		_, _, isItem := records.ItemOf(file)
		return !isItem
	})
	if len(paths) == 0 {
		return nil, nil
	}
	head, err := w.ask("rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return nil, err
	}
	held, err := w.entriesOf(head)
	if err != nil {
		return nil, err
	}
	versions := make([]string, len(paths))
	for n, file := range paths {
		versions[n] = held[w.fromRoot(file)]
	}
	texts, err := w.textsOf(versions...)
	if err != nil {
		return nil, err
	}
	had := map[int]bool{}
	for n, file := range paths {
		itemType, number, _ := records.ItemOf(file)
		if read.ItemWith(records.Item{Path: file, Type: itemType, Number: number}, texts[n]).Theme != "" {
			had[number] = true
		}
	}
	return had, nil
}

// commitWithModel commits what was changed by hand, with the model that it uses when it is later than the one of the
// records.
func (w writer) commitWithModel(version int, paths []string, message string) error {
	raised, model, undo, err := w.raiseModel(records.ModelMark{Version: version, Release: w.release})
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

// joinModels keeps the later model of the two sides, which the records of both use.
func (w writer) joinModels(ours, theirs []byte) (records.ModelMark, bool) {
	here, hereErr := records.ReadModel(ours)
	there, thereErr := records.ReadModel(theirs)
	if hereErr != nil || thereErr != nil {
		return records.ModelMark{}, false
	}
	if there.Version > here.Version {
		return there, true
	}
	return here, true
}

// LaterModel says, as a write would refuse, that the records are of a model that this xp only reads, or that the file
// of the model cannot be read.
func (s Store) LaterModel() error {
	if !s.Exists() {
		return nil
	}
	return s.unlocked().refuseLaterModel()
}
