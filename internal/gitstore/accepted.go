package gitstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// The files at the root that the person accepted, and the last ones that they were shown. They are in the folder of
// git, so no other host brings them.
const (
	acceptedHooks = "xp-hooks"
	shownHooks    = "xp-hooks-shown"
)

const mostShown = 50 * 1024

// OtherHooks says that the files at the root are not the ones that the person accepted on this host.
type OtherHooks struct{ files []string }

func (o OtherHooks) Error() string {
	return "the files at the root of the records that the hooks run with are not the ones that the person accepted on this machine, by a sync, by hand or by a release of xp that brought them up to date: " +
		strings.Join(o.files, ", ") + "; so xp runs no hook and writes nothing; run xp setup --only hooks, which shows what changed and asks: the person decides, and nobody accepts for them"
}

// rootOfHooks answers by its name what each file at the root has that git tracks, or that xp setup writes. Any may be the
// configuration of a hook, or a program that one runs. The .gitignore is of git only, and one that git does not track
// came from no other host. The model of the records is a number, which no hook can run, and is raised by a write.
func (s Store) rootOfHooks() (map[string][]byte, error) {
	w := s.unlocked()
	tracked, err := w.entriesOfIndex(nil)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, name := range append(slices.Collect(maps.Keys(tracked)), hooksFile, markdownFile) {
		if strings.Contains(name, "/") || name == ".gitignore" {
			continue
		}
		there, err := w.look(name)
		if err != nil {
			return nil, err
		}
		// Windows keeps in the folder no mode that makes a program of a file, and git there only in the index.
		isProgram := there.mode != "100644" || tracked[name].mode == executable
		if _, err := records.ReadModel(there.text); name == records.ModelFile && !isProgram && err == nil {
			continue
		}
		if strings.HasPrefix(there.mode, "100") {
			files[name] = there.text
		}
	}
	return files, nil
}

// keptHooks answers the copies that keepHooks left.
func (s Store) keptHooks(folder string) (map[string][]byte, error) {
	entries, err := os.ReadDir(s.git(folder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files := map[string][]byte{}
	for _, entry := range entries {
		if files[entry.Name()], err = os.ReadFile(s.git(folder, entry.Name())); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// differentIn answers the names of what is new, changed or gone.
func differentIn(now, before map[string][]byte) []string {
	var names []string
	for name, text := range now {
		if was, existed := before[name]; !existed || !bytes.Equal(text, was) {
			names = append(names, name)
		}
	}
	for name := range before {
		if _, isThere := now[name]; !isThere {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// RefuseOtherHooks refuses nothing when the hooks are not accepted or have no configuration, since then none runs.
func (s Store) RefuseOtherHooks() error { return s.refuseOtherHooks(s) }

func (s Store) refuseOtherHooks(where Store) error {
	if !s.checks {
		return nil
	}
	now, err := where.rootOfHooks()
	if _, isThere := now[hooksFile]; err != nil || !isThere {
		return err
	}
	accepted, err := s.keptHooks(acceptedHooks)
	if err != nil {
		return err
	}
	different := differentIn(now, accepted)
	if len(different) == 0 {
		return nil
	}
	for n, name := range different {
		different[n] = filepath.Join(s.root, printableName(name))
	}
	return OtherHooks{different}
}

// Shown is what the hooks run with, as the person is asked about it.
type Shown struct {
	// What is different in each file from what they accepted, or else from what xp writes.
	Changes string
	// It had been shown before, or nothing is different.
	IsKnown bool

	files map[string][]byte
}

func (s Store) ShowHooks() (Shown, error) {
	now, err := s.rootOfHooks()
	base, baseErr := s.keptHooks(acceptedHooks)
	before, beforeErr := s.keptHooks(shownHooks)
	if err := errors.Join(err, baseErr, beforeErr); err != nil {
		return Shown{}, err
	}
	if len(base) == 0 {
		base = map[string][]byte{hooksFile: []byte(defaultHooks), markdownFile: []byte(defaultMarkdown)}
	}
	if err := s.keepHooks(shownHooks, now); err != nil {
		return Shown{}, err
	}
	var changes strings.Builder
	for _, name := range differentIn(now, base) {
		text, err := showChange(name, base, now)
		if err != nil {
			return Shown{}, err
		}
		changes.WriteString(text)
	}
	return Shown{files: now, Changes: changes.String(), IsKnown: changes.Len() == 0 || len(differentIn(now, before)) == 0}, nil
}

func showChange(name string, before, now map[string][]byte) (string, error) {
	was, existed := before[name]
	is, isThere := now[name]
	what := "changed"
	if !existed {
		what = "new"
	} else if !isThere {
		what = "gone"
	}
	title := printableName(name) + ", " + what + ":"
	if !isText(was) || !isText(is) {
		return fmt.Sprintf("%s %d bytes, not text or too large to show\n", title, len(is)), nil
	}
	lines, err := linesThatChanged(was, is)
	if err != nil || lines == "" {
		return title + " 0 bytes\n", err
	}
	return title + "\n" + printable(lines), nil
}

// linesThatChanged has git compare where it finds no repository, because the attributes of one would have it show other
// than what the files have.
func linesThatChanged(was, is []byte) (lines string, err error) {
	folder, err := os.MkdirTemp("", "xp-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	if err := errors.Join(os.WriteFile(filepath.Join(folder, "was"), was, 0o600), os.WriteFile(filepath.Join(folder, "is"), is, 0o600)); err != nil {
		return "", err
	}
	cmd := program.Command(context.Background(), "git", append(slices.Clone(neutral), "diff", "--no-index", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--", "was", "is")...)
	cmd.Dir, cmd.Env = folder, environment("GIT_DIR="+filepath.Join(folder, "none"))
	_, err = runCommand(cmd, "diff")
	different, isDifferent := errors.AsType[gitFailure](err)
	if err != nil && (!isDifferent || different.code != 1) {
		return "", err
	}
	if _, after, has := strings.Cut(different.output, "\n@@"); has {
		return "@@" + after, nil
	}
	return "", nil
}

func isText(content []byte) bool {
	return len(content) <= mostShown && utf8.Valid(content) && !bytes.Contains(content, []byte{0})
}

func (s Store) keepHooks(folder string, files map[string][]byte) error {
	err := errors.Join(os.RemoveAll(s.git(folder)), os.Mkdir(s.git(folder), 0o700))
	for name, text := range files {
		err = errors.Join(err, os.WriteFile(s.git(folder, name), text, 0o600))
	}
	return err
}

func printableName(name string) string { return strings.ReplaceAll(printable(name), "\n", `\n`) }

// printable shows what a terminal would obey, or would not show, in place of giving it to one.
func printable(text string) string {
	var safe strings.Builder
	for _, r := range text {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			safe.WriteRune(r)
		} else {
			safe.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		}
	}
	return safe.String()
}

// AcceptHooks downloads what was shown, has git run it at each commit of the person, unless their git looks for the
// hooks elsewhere, and keeps that it was accepted. The download comes first, so that a failure of the network leaves
// no hook that would stop the commits of the person.
func (s Store) AcceptHooks(shown Shown) error {
	// The person took their time to answer, and a sync may have brought another.
	if now, err := s.rootOfHooks(); err != nil || len(differentIn(now, shown.files)) > 0 {
		return errors.Join(err, errors.New("the files at the root of the records changed after they were shown"))
	}
	if err := s.downloadHooks(shownHooks); err != nil {
		return err
	}
	elsewhere, err := s.HooksElsewhere()
	if err != nil {
		return err
	}
	if elsewhere == "" {
		if err := s.preCommit("install"); err != nil {
			return err
		}
	}
	return s.keepHooks(acceptedHooks, shown.files)
}
