package gitstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Ignored answers which of the files git leaves out, and those it would leave out with the rules given: the text of
// each .gitignore that is not in the folder yet, by its path. What git already has is not ignored, whatever a rule says.
func (s Store) Ignored(files []string, rules map[string]string) (ignored []string, err error) {
	w := writer{Store: s}
	if _, err := os.Stat(s.git("HEAD")); err != nil {
		return nil, nil
	}
	// Git refuses to answer about what is below a link, where nothing is written.
	here := slices.DeleteFunc(slices.Clone(files), func(file string) bool { return w.refuseThroughLink(file) != nil })
	if ignored, err = w.ignoredIn(s.root, here); err != nil || len(rules) == 0 {
		return ignored, err
	}
	also, err := w.ignoredBy(rules, files)
	return append(ignored, also...), err
}

// ignoredBy answers what git would ignore with no other .gitignore than those given, by their paths.
func (w writer) ignoredBy(rules map[string]string, files []string) (ignored []string, err error) {
	apart, err := os.MkdirTemp(w.git(), "xp-ignored-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(apart)) }()
	if err := os.MkdirAll(filepath.Join(apart, w.folder), 0o700); err != nil {
		return nil, err
	}
	for file, text := range rules {
		target := filepath.Join(apart, w.folder, file)
		if err := errors.Join(os.MkdirAll(filepath.Dir(target), 0o700), os.WriteFile(target, []byte(text), 0o600)); err != nil {
			return nil, err
		}
	}
	return w.ignoredIn(apart, files)
}

// A record is written also when the person ignores it, but the code of a spike may have their secrets.
func (w writer) ignoredCode(files []string) ([]string, error) {
	return w.ignoredIn(w.root, slices.DeleteFunc(slices.Clone(files), func(file string) bool { return !records.IsCode(inProject(file)) }))
}

func (w writer) ignoredIn(tree string, files []string) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	// With the index, git would take a name such as [id].js for a pattern, and refuse what is in a submodule.
	cmd := program.Command(context.Background(), "git", "check-ignore", "--no-index", "-z", "--stdin")
	cmd.Dir = filepath.Join(tree, w.folder)
	cmd.Env = append(inherited("GIT_CONFIG"), "LC_ALL=C", "GIT_DIR="+w.git(), "GIT_WORK_TREE="+tree)
	cmd.Stdin = strings.NewReader(strings.Join(files, "\x00") + "\x00")
	answer, err := runCommand(cmd, "check-ignore")
	if failure, failed := errors.AsType[gitFailure](err); failed && failure.code == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	held, err := w.run(nil, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	tracked := map[string]bool{}
	for _, file := range split(held) {
		tracked[file] = true
	}
	return slices.DeleteFunc(split(answer), func(file string) bool { return tracked[file] }), nil
}

func (w writer) there(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool {
		_, err := os.Lstat(w.Path(file))
		return err != nil
	})
}

func (w writer) refuseIgnoredCode(change Change) error {
	var files []string
	for _, file := range change.written() {
		files = append(files, change.sourceOf(file))
	}
	ignored, err := w.ignoredCode(files)
	if err != nil || len(ignored) == 0 {
		return err
	}
	return fmt.Errorf("git ignores %s, and xp never commits the code of a spike that git ignores, so nothing was changed; "+
		"leave it out, or correct the .gitignore, and try again", w.paths(ignored))
}

// goAlong answers the code that git ignores in a place, and where it goes when the place moves.
func (w writer) goAlong(move records.Move) (hidden []records.Move, err error) {
	others, err := w.run(nil, "ls-files", "--others", "-z", "--", move.From)
	if err != nil {
		return nil, err
	}
	ignored, err := w.ignoredCode(split(others))
	for _, file := range ignored {
		hidden = append(hidden, records.Move{From: file, To: move.To + strings.TrimPrefix(file, move.From)})
	}
	return hidden, err
}

// refuseNoLongerIgnored looks at what git ignored, where it goes: the rule may be of the place that is left, and the
// next write would commit what it kept out. The rules are nil for who already did the moves.
func (w writer) refuseNoLongerIgnored(hidden []records.Move, rules map[string]string, again string) error {
	var places []string
	for _, file := range hidden {
		places = append(places, file.To)
	}
	ask := w.ignoredCode
	if rules != nil {
		ask = func(files []string) ([]string, error) { return w.ignoredBy(rules, files) }
	}
	ignored, err := ask(places)
	if err != nil {
		return err
	}
	isIgnored := map[string]bool{}
	for _, file := range ignored {
		isIgnored[file] = true
	}
	var seen []string
	for _, file := range hidden {
		if isIgnored[file.To] {
			continue
		}
		name := w.Path(file.From)
		if file.From != file.To {
			name += ", which goes to " + w.Path(file.To)
		}
		seen = append(seen, name)
	}
	if len(seen) == 0 {
		return nil
	}
	return fmt.Errorf("git ignores files of a spike now, and would not ignore them after this: %s; "+
		"nothing was changed; put the rule in the .gitignore of the spike, or, when it is already there, move them out of the spike, and %s", strings.Join(seen, "; "), again)
}

func (w writer) paths(files []string) string {
	whole := make([]string, len(files))
	for n, file := range files {
		whole[n] = w.Path(file)
	}
	return strings.Join(whole, ", ")
}

// commitTakenOut commits that the person took out of git the code that it ignores now. The file is still there, so
// any commit of its path would put it back.
func (w writer) commitTakenOut(project string) error {
	removed, holds := w.removedFromIndex(project)
	if !holds {
		answer, err := w.run(nil, "diff", "--cached", "--name-only", "--diff-filter=D", "--no-renames", "--relative", "-z", "--", project)
		if err != nil {
			return err
		}
		removed = split(answer)
	}
	out, err := w.ignoredCode(w.there(removed))
	if err != nil {
		return err
	}
	return w.takeOut(out, project+": code that git ignores taken out by hand")
}

// takeOut commits that the files are in git no more, and leaves them in the folder.
func (w writer) takeOut(out []string, message string) error {
	if len(out) == 0 {
		return nil
	}
	var lines strings.Builder
	for _, file := range out {
		fmt.Fprintf(&lines, "0 %s\t%s\x00", noObject, filepath.ToSlash(filepath.Join(w.folder, file)))
	}
	head, err := w.ask("rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	tree, err := w.changeTree(head, lines.String())
	if err != nil {
		return err
	}
	commit, err := w.commitTree(tree, message, head)
	if err != nil {
		return err
	}
	_, err = w.run(nil, "update-ref", "-m", "commit: taken out by hand", "HEAD", commit, head)
	return err
}
