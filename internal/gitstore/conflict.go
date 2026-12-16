package gitstore

import (
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var markOfConflict = regexp.MustCompile(`^(?:(?:<{7}|>{7}|\|{7})(?: .*)?|={7})\r?$`)

// conclude commits the merge that is open, with each file as the person left it in the folder.
func (s Store) conclude(out *Outcome) error {
	return s.locked(func(w writer) error {
		w = w.whole()
		if err := w.open(); err != nil {
			return err
		}
		if _, err := os.Stat(w.git("MERGE_HEAD")); err != nil {
			return nil
		}
		if at, err := w.position(); err != nil || !at.merging {
			return err
		}
		files, err := w.filesOfMerge()
		if err != nil {
			return err
		}
		if err := w.refuseUnsolved(files); err != nil {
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

// Git cannot add what is in neither the index nor the folder, as when its deletion is staged.
func (w writer) addAll(files []string) error {
	held, err := w.run(nil, "ls-files", "-z")
	if err != nil {
		return err
	}
	inIndex := strings.Split(held, "\x00")
	var paths []string
	for _, file := range files {
		if _, err := os.Lstat(w.Path(file)); err == nil || slices.Contains(inIndex, file) {
			paths = append(paths, file)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return w.runOn(paths, "add", "--force", "--all")
}

func (w writer) filesOfMerge() ([]string, error) {
	answer, err := w.run(nil, "diff", "--cached", "--name-only", "--no-renames", "-z", "HEAD")
	if err != nil {
		return nil, err
	}
	var files []string
	for file := range strings.SplitSeq(answer, "\x00") {
		if file != "" && !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	return files, nil
}

func (w writer) refuseUnsolved(files []string) error {
	var left []string
	for _, file := range files {
		marked, err := w.hasMarks(file)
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
func (w writer) hasMarks(file string) (bool, error) {
	now, err := w.look(file)
	if err != nil || !strings.HasPrefix(now.mode, "100") {
		return false, err
	}
	var marks []string
	for line := range strings.Lines(string(now.text)) {
		if line = strings.TrimSuffix(line, "\n"); markOfConflict.MatchString(line) {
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
