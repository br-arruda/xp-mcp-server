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
	"strconv"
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
		if err := w.commitAllByHand(); err != nil {
			return err
		}
		if at, err = w.position(); err != nil || at.tip == "" {
			return err
		}
		if err := w.refuseRewritten(at); err != nil {
			return err
		}
		// From here on it was received, also when there is a conflict in it.
		if err := w.remember(at.branch, at.tip); err != nil || at.behind == 0 {
			return err
		}
		return w.joinWith(at, asked, out)
	})
}

func (w writer) joinWith(at position, asked bool, out *Outcome) error {
	joined, renumbered, err := w.computeJoin(at)
	if err != nil {
		return err
	}
	if len(joined.conflicts) > 0 && !asked {
		return stuck{fmt.Errorf("%s changed here and on another host in a way that git cannot join, so nothing arrives and nothing is sent; run xp sync to solve it",
			inWords(described(joined.conflicts)))}
	}
	if err := w.advance(joined.advance); err != nil {
		return err
	}
	out.Renumbered = append(out.Renumbered, renumbered...)
	if len(joined.conflicts) == 0 {
		out.Arrived += at.behind
		return nil
	}
	for _, file := range joined.conflicts {
		out.Conflicts = append(out.Conflicts, w.Path(file))
	}
	return stuck{fmt.Errorf("%s changed here and on another host in a way that git cannot join, and a merge was opened; correct each file and run xp sync again, "+
		"or leave it with git merge --abort in %s", inWords(described(joined.conflicts)), w.root)}
}

// described names each record once; the folder of the project is left out, as in the path of a file.
func described(files []string) []string {
	var names []string
	for _, file := range files {
		if name := records.Describe(inProject(file)); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func inWords(names []string) string {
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
	if err != nil || len(changed) == 0 {
		return err
	}
	projects, err := w.projectsInFolder()
	if err != nil {
		return err
	}
	for _, project := range projects {
		if !slices.ContainsFunc(changed, func(entry uncommitted) bool { return inPath(entry.file, project) }) {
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
	conflicts []string
}

func (w writer) computeJoin(at position) (joined, []Renumbered, error) {
	if at.ahead == 0 {
		tree, err := w.treeOf(at.tip)
		return joined{advance: advance{From: at.head, Head: at.tip, Tree: tree}}, nil, err
	}
	base, err := w.ask("merge-base", at.head, at.tip)
	if err != nil {
		return joined{}, nil, err
	}
	ours, moves, renumbered, err := w.renumber(at, base)
	if err != nil {
		return joined{}, nil, err
	}
	merged, err := w.merge(ours, at.tip)
	if err != nil {
		return joined{}, nil, err
	}
	result := joined{advance: advance{From: at.head, Head: ours, Tree: merged.tree, Moves: moves}, conflicts: slices.Sorted(maps.Keys(merged.stages))}
	if len(result.conflicts) > 0 {
		result.Merging, result.Stages = at.tip, merged.stages.asIndex()
		return result, renumbered, nil
	}
	result.Head, err = w.commitTree(merged.tree, "Join of what another host wrote", ours, at.tip)
	return result, renumbered, err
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

type merged struct {
	tree   string
	stages stages
}

// merge leaves to git all that it can join; in a record, the date of the change is first made the
// same on both sides, so that it alone is never a conflict.
func (w writer) merge(ours, theirs string) (merged, error) {
	answer, err := w.run(nil, "-c", "merge.directoryRenames=true", "-c", "merge.renames=true", "-c", "merge.conflictStyle=merge",
		"merge-tree", "--write-tree", "-z", "--no-messages", "--allow-unrelated-histories", ours, theirs)
	if err == nil {
		return merged{tree: strings.Trim(answer, "\x00\n")}, nil
	}
	failure, failed := errors.AsType[gitFailure](err)
	if !failed || failure.code != 1 {
		return merged{}, err
	}
	tree, rest, _ := strings.Cut(failure.output, "\x00")
	if strings.Trim(rest, "\x00") == "" {
		return merged{}, fmt.Errorf("git found a conflict in no file: %s", failure.message)
	}
	result := merged{tree: tree, stages: stages{}}
	for line := range strings.SplitSeq(strings.TrimRight(rest, "\x00"), "\x00") {
		object, file, _ := strings.Cut(line, "\t")
		last := strings.LastIndex(object, " ")
		stage, err := strconv.Atoi(object[last+1:])
		if err != nil {
			return merged{}, fmt.Errorf("git merge-tree answered %q, which is not known", line)
		}
		if result.stages[file] == nil {
			result.stages[file] = map[int]string{}
		}
		result.stages[file][stage] = object[:last]
	}
	var lines strings.Builder
	for _, file := range slices.Sorted(maps.Keys(result.stages)) {
		line, solved, err := w.mergeFile(file, result.stages[file])
		if err != nil {
			return merged{}, err
		}
		lines.WriteString(line)
		if solved {
			delete(result.stages, file)
		}
	}
	if lines.Len() == 0 {
		return result, nil
	}
	result.tree, err = w.changeTree(result.tree, lines.String())
	return result, err
}

// mergeFile answers the line of the index that puts the joined file there, with the marks of git where
// it still conflicts; one that is not a text on both sides stays as git left it.
func (w writer) mergeFile(file string, versions map[int]string) (line string, solved bool, err error) {
	mode, _, _ := strings.Cut(versions[2], " ")
	if !strings.HasPrefix(mode, "100") || !strings.HasPrefix(versions[3], mode) {
		return "", false, nil
	}
	var contents [4][]byte
	for stage, version := range versions {
		_, object, _ := strings.Cut(version, " ")
		content, err := w.run(nil, "cat-file", "blob", object)
		if err != nil {
			return "", false, err
		}
		if contents[stage] = []byte(content); isBinary(contents[stage]) {
			return "", false, nil
		}
	}
	if records.RecordOf(inProject(file)) != "" && strings.HasSuffix(file, ".md") {
		contents[1], contents[2], contents[3] = records.WithTheLastUpdate(contents[1], contents[2], contents[3])
	}
	content, solved, err := w.mergeContents(contents)
	if err != nil {
		return "", false, err
	}
	object, err := w.run([]byte(content), "hash-object", "-w", "--stdin")
	return mode + " " + strings.TrimSpace(object) + "\t" + file + "\x00", solved, err
}

func (w writer) mergeContents(contents [4][]byte) (content string, solved bool, err error) {
	apart, err := os.MkdirTemp(w.git(), "xp-merge-")
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(apart)) }()
	var files []string
	for _, stage := range []int{2, 1, 3} {
		files = append(files, filepath.Join(apart, strconv.Itoa(stage)))
		if err := os.WriteFile(files[len(files)-1], contents[stage], 0o600); err != nil {
			return "", false, err
		}
	}
	content, err = w.run(nil, append([]string{"merge-file", "-p", "-L", "this host", "-L", "before", "-L", "another host"}, files...)...)
	// The code is how many conflicts there are.
	if failure, failed := errors.AsType[gitFailure](err); failed && failure.code < 128 {
		return failure.output, false, nil
	}
	return content, err == nil, err
}
