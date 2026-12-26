package gitstore

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// whole is the writer for all that is in the repository, whose paths start at its root.
func (w writer) whole() writer {
	w.folder = ""
	return w
}

// unlocked is for what reads, or changes only a reference, while another command may write.
func (s Store) unlocked() writer { return writer{Store: s}.whole() }

// join puts in the folder what was fetched, after what was changed by hand is committed. It is
// computed apart, so the folder changes only when the result is whole.
func (s Store) join(asked bool, out *Outcome) error {
	return s.locked(func(w writer) error {
		w = w.whole()
		if err := w.open(); err != nil {
			return err
		}
		at, err := w.position()
		if err != nil {
			return stuck{err}
		}
		if at.merging {
			return stuck{fmt.Errorf("a merge of the records is open in %s; correct the files that conflict and run xp sync, or leave it with git merge --abort", w.root)}
		}
		if err := w.refuseUnfinishedWork(); err != nil {
			return stuck{err}
		}
		here, err := w.model()
		if err != nil {
			return stuck{err}
		}
		var byHand error
		// What the person changed here waits, as any write of a model that this xp only reads.
		if w.laterThanKnown(here) == nil {
			byHand = heldByHooks(w.commitAllByHand())
		}
		// The hooks that the person accepts next may be among what is new, and what they did not see stays here.
		if _, isOther := errors.AsType[OtherHooks](byHand); byHand != nil && !isOther {
			return byHand
		}
		err = w.joinWhatIsNew(asked, out)
		out.ByHand = byHand != nil && err == nil
		if err != nil && byHand != nil {
			return fmt.Errorf("%w; besides, %w", err, byHand)
		}
		return errors.Join(err, byHand)
	})
}

func (w writer) joinWhatIsNew(asked bool, out *Outcome) error {
	at, err := w.position()
	if err != nil || at.tip == "" {
		return err
	}
	if err := w.refuseRewritten(at); err != nil {
		return err
	}
	// From here on it was received, also when there is a conflict in it.
	if err := w.remember(at.branch, at.tip); err != nil || at.behind == 0 {
		return err
	}
	if err := w.refuseJoinOfLaterModel(at); err != nil {
		return stuck{err}
	}
	return w.joinWith(at, asked, out)
}

func (w writer) joinWith(at position, asked bool, out *Outcome) error {
	joined, err := w.computeJoin(at)
	if err != nil {
		return err
	}
	if len(joined.Conflicts) > 0 && !asked {
		out.Started = append(out.Started, joined.lost...)
		return errors.Join(stuck{fmt.Errorf("%s changed here and on another host in a way that cannot be joined, so nothing arrives and nothing is sent; run xp sync to solve it",
			joined.inWords())}, w.leaveToTell(Notices{Started: joined.lost}))
	}
	if err := w.advance(joined.advance); err != nil {
		return err
	}
	out.Renumbered = append(out.Renumbered, joined.Notices.Renumbered...)
	out.Started = append(out.Started, joined.Notices.Started...)
	if len(joined.Conflicts) == 0 {
		out.Arrived += at.behind
		return nil
	}
	return w.tellOfMerge(joined.toSolve, out)
}

func (w writer) tellOfMerge(merge toSolve, out *Outcome) error {
	for _, file := range merge.Conflicts {
		out.Conflicts = append(out.Conflicts, w.Path(file))
	}
	return stuck{fmt.Errorf("%s changed here and on another host in a way that cannot be joined, and a merge was opened; correct each file and run xp sync again, and not git add -A, "+
		"or leave it with git merge --abort in %s", merge.inWords(), w.root)}
}

// inWords names each record once; the folder of the project is left out, as in the path of a file.
func (m toSolve) inWords() string {
	var names []string
	for _, file := range m.Conflicts {
		name := records.Describe(inProject(file))
		if slices.ContainsFunc(m.InTwo, func(place string) bool { return inPath(file, place) }) {
			name += " (each moved it to another iteration, so take it out of one of the two)"
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// inProject answers the path from the folder of the project on, where one is told by the path.
func inProject(file string) string {
	parts := strings.Split(file, "/")
	for n := range parts {
		if rest := strings.Join(parts[n:], "/"); records.RecordOf(rest) != "" {
			return rest
		}
	}
	return file
}

// The folder may hold the records of several repositories, and each has its projects.
func (w writer) projectsInFolder() ([]string, error) {
	var projects []string
	err := filepath.WalkDir(w.root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		if entry.Name() == ".git" {
			return fs.SkipDir
		}
		if _, err := os.Stat(filepath.Join(file, records.ProjectPath(""))); err != nil || file == w.root {
			return nil
		}
		project, err := filepath.Rel(w.root, file)
		if err != nil {
			return err
		}
		projects = append(projects, filepath.ToSlash(project))
		return fs.SkipDir
	})
	return projects, err
}

func (w writer) commitAllByHand() error {
	changed, err := w.status()
	if err != nil {
		return err
	}
	root, err := w.changedAtRoot()
	if err != nil || len(changed)+len(root) == 0 {
		return err
	}
	w.sight.entries = changed
	if err := w.RefuseOtherHooks(); err != nil {
		return err
	}
	if err := w.commitRootTakenOut(); err != nil {
		return err
	}
	projects, err := w.projectsInFolder()
	if err != nil {
		return err
	}
	isChanged := func(place string) bool {
		return slices.ContainsFunc(changed, func(entry uncommitted) bool { return inPath(entry.file, place) })
	}
	if len(root) > 0 || slices.ContainsFunc(projects, isChanged) {
		if err := w.commitRoot(); err != nil {
			return err
		}
	}
	for _, project := range projects {
		if !isChanged(project) {
			continue
		}
		of := w
		of.folder, of.ignored = path.Dir(project), map[string]bool{}
		if _, err := of.commitWhatIsNot(path.Base(project)); err != nil {
			return err
		}
	}
	return nil
}

type joined struct {
	advance
	// What did not stay of this host in this join, and not in one that arrives.
	lost []AlreadyStarted
}

func (w writer) computeJoin(at position) (joined, error) {
	undone, err := w.undoneIn(at)
	if err != nil {
		return joined{}, err
	}
	if at.ahead == 0 {
		tree, err := w.treeOf(at.tip)
		return joined{advance: advance{From: at.head, Moved: at.head, Head: at.tip, Tree: tree, Notices: Notices{Started: undone}}}, err
	}
	base, err := w.ask("merge-base", at.head, at.tip)
	if err != nil {
		return joined{}, err
	}
	ours, r, err := w.renumber(at, base)
	if err != nil {
		return joined{}, err
	}
	merged, err := w.merge(r.base, r.ours, r.theirs)
	if err != nil {
		return joined{}, err
	}
	tree, err := w.changeTree(ours, r.ours.difference(merged.entries))
	if err != nil {
		return joined{}, err
	}
	result := joined{advance: advance{From: at.head, Head: ours, Tree: tree, Moves: r.moves, Moved: r.moved, toSolve: toSolve{Conflicts: slices.Sorted(maps.Keys(merged.stages)), InTwo: merged.inTwo},
		Notices: Notices{Renumbered: r.records, Started: append(undone, merged.started...)}}, lost: merged.started}
	if len(result.Conflicts) > 0 {
		result.Merging, result.Stages = at.tip, merged.stages.asIndex()
		return result, nil
	}
	result.Head, err = w.commitTree(tree, "Join of what another host wrote", ours, at.tip)
	return result, err
}

func (w writer) treeOf(commit string) (string, error) {
	if commit == "" {
		return w.emptyTree()
	}
	return w.ask("rev-parse", commit+"^{tree}")
}

func (w writer) emptyTree() (string, error) {
	return w.ask("hash-object", "-w", "-t", "tree", "--stdin")
}

func (w writer) commitTree(tree, message string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	commit, err := w.run([]byte(message+"\n\nXp-Write: "+rand.Text()+"\n"), args...)
	return strings.TrimSpace(commit), err
}

// changeTree answers the tree with the lines given, as git update-index reads them, put in another.
func (w writer) changeTree(tree, lines string) (string, error) {
	apart := []string{"GIT_INDEX_FILE=" + w.git("xp-index")}
	if err := os.RemoveAll(w.git("xp-index")); err != nil {
		return "", err
	}
	if _, err := w.runWith(apart, nil, "read-tree", tree); err != nil {
		return "", err
	}
	if _, err := w.runWith(apart, []byte(lines), "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	changed, err := w.runWith(apart, nil, "write-tree")
	return strings.TrimSpace(changed), errors.Join(err, os.RemoveAll(w.git("xp-index")))
}

// stages are, by path and then by 1 for the base, 2 for this host and 3 for the other, the mode and
// the object of each version that git could not join.
type stages map[string]map[int]string

func (s stages) add(file string, versions ...string) {
	s[file] = map[int]string{}
	for n, version := range versions {
		if version != "" {
			s[file][n+1] = version
		}
	}
}

func (s stages) asIndex() string {
	var lines strings.Builder
	for _, file := range slices.Sorted(maps.Keys(s)) {
		fmt.Fprintf(&lines, "0 %s\t%s\x00", noObject, file)
		for _, stage := range slices.Sorted(maps.Keys(s[file])) {
			fmt.Fprintf(&lines, "%s %d\t%s\x00", s[file][stage], stage, file)
		}
	}
	return lines.String()
}

const noObject = "0000000000000000000000000000000000000000"
