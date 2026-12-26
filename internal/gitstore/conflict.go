package gitstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// The line in the middle is also the one that makes a heading of the line before it, so it tells of a
// conflict only in a file that had one.
var (
	markOfConflict = regexp.MustCompile(`^(?:<{7,}|>{7,}|\|{7,})(?: .*)?\r?$`)
	middleMark     = regexp.MustCompile(`^={7,}(?: .*)?\r?$`)
)

// conclude commits the merge that is open, with each file as the person left it in the folder.
func (s Store) conclude(out *Outcome) error {
	return s.locked(func(w writer) (err error) {
		w = w.whole()
		if err := w.open(); err != nil {
			return err
		}
		if untold, err := w.untoldMerge(); err != nil {
			return err
		} else if untold != nil {
			return w.tellOfMerge(*untold, out)
		}
		if _, err := os.Stat(w.git("MERGE_HEAD")); err != nil {
			return nil
		}
		if at, err := w.position(); err != nil || !at.merging {
			return err
		}
		takeBack, err := w.concludeSpikes("HEAD")
		defer func() {
			if err != nil {
				err = errors.Join(err, takeBack())
			}
		}()
		if err != nil {
			return err
		}
		files, conflicts, err := w.filesOfMerge()
		if err != nil {
			return err
		}
		if err := w.refuseUnsolved(files, conflicts); err != nil {
			return err
		}
		if err := w.addAll(files); err != nil {
			return err
		}
		if _, err := w.run(nil, "commit", "--quiet", "--no-verify", "--cleanup=verbatim", "--message", mergeMessage); err != nil {
			return err
		}
		out.Concluded = true
		return nil
	})
}

// addAll has the hooks look at what this host brings to the merge, since what arrived is already on the remote.
// Git cannot add what is in neither the index nor the folder, as when its deletion is staged.
func (w writer) addAll(files []string) error {
	held, err := w.run(nil, "ls-files", "-z")
	if err != nil {
		return err
	}
	inIndex := split(held)
	var paths []string
	for _, file := range files {
		if _, err := os.Lstat(w.Path(file)); err == nil || slices.Contains(inIndex, file) {
			paths = append(paths, file)
		}
	}
	ignored, err := w.ignoredCode(w.there(paths))
	if err != nil {
		return err
	}
	paths = slices.DeleteFunc(paths, func(file string) bool { return slices.Contains(ignored, file) })
	if len(paths) == 0 {
		return nil
	}
	seen, err := w.checkByHand(paths, "HEAD", "MERGE_HEAD")
	if err != nil {
		return err
	}
	taker, done, err := w.taking(seen)
	if err != nil {
		return err
	}
	defer done()
	return taker.runOn(paths, "add", "--force", "--all")
}

func (w writer) filesOfMerge() (files, conflicts []string, err error) {
	if conflicts, err = w.filesInConflict(); err != nil {
		return nil, nil, err
	}
	answer, err := w.run(nil, "diff", "--cached", "--name-only", "--no-renames", "-z", "HEAD")
	if err != nil {
		return nil, nil, err
	}
	files = append(split(answer), conflicts...)
	slices.Sort(files)
	return slices.Compact(files), conflicts, nil
}

func split(answer string) []string {
	return strings.FieldsFunc(answer, func(r rune) bool { return r == 0 })
}

// filesInConflict counts also those that the person told git were solved, which are only in the message
// that git, as xp, left for the merge.
func (w writer) filesInConflict() ([]string, error) {
	answer, err := w.run(nil, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	files := split(answer)
	message, err := os.ReadFile(w.git("MERGE_MSG"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for line := range strings.Lines(string(message)) {
		if file, isFile := strings.CutPrefix(strings.TrimSuffix(line, "\n"), listedConflict); isFile {
			files = append(files, file)
		}
	}
	return files, nil
}

const listedConflict = "#\t"

func (w writer) refuseUnsolved(files, conflicts []string) error {
	var left []string
	for _, file := range files {
		marked, err := w.hasMarks(file, slices.Contains(conflicts, file))
		if err != nil {
			return err
		}
		if marked {
			left = append(left, w.Path(file)+" still has the marks of the conflict")
		}
	}
	projects, err := w.projectsInFolder()
	if err != nil {
		return err
	}
	for _, project := range projects {
		if !slices.ContainsFunc(files, func(file string) bool { return inPath(file, project) }) {
			continue
		}
		read, err := records.Read(os.DirFS(w.Path(path.Dir(project))), path.Base(project))
		if err != nil {
			return err
		}
		for _, problem := range read.Problems {
			problem.Path = path.Join(path.Dir(project), problem.Path)
			if whole := w.Path(problem.Path); slices.Contains(files, problem.Path) && !slices.Contains(left, whole+" still has the marks of the conflict") {
				problem.Path = whole
				left = append(left, problem.Error())
			}
		}
	}
	if len(left) == 0 {
		return nil
	}
	return fmt.Errorf("the merge is still open, because %s; correct it and run xp sync again, or leave the merge with git merge --abort in %s",
		strings.Join(left, ", and "), w.root)
}

// hasMarks looks only for a line that neither side had, because a record may tell of marks.
func (w writer) hasMarks(file string, inConflict bool) (bool, error) {
	now, err := w.look(file)
	if err != nil || !strings.HasPrefix(now.mode, "100") {
		return false, err
	}
	var marks []string
	for line := range strings.Lines(string(now.text)) {
		if line = strings.TrimSuffix(line, "\n"); markOfConflict.MatchString(line) || inConflict && middleMark.MatchString(line) {
			marks = append(marks, line)
		}
	}
	if len(marks) == 0 {
		return false, nil
	}
	sides := ""
	for _, side := range []string{"HEAD", "MERGE_HEAD"} {
		had, err := w.run(nil, "cat-file", "blob", side+":"+file)
		if _, failed := errors.AsType[gitFailure](err); err != nil && !failed {
			return false, err
		}
		sides += "\n" + had + "\n"
	}
	return slices.ContainsFunc(marks, func(mark string) bool { return !strings.Contains(sides, "\n"+mark+"\n") }), nil
}

func (s Store) IsMerging() bool {
	_, err := os.Stat(s.git("MERGE_HEAD"))
	return err == nil
}
