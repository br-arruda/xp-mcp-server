package gitstore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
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
	return "the files at the root of the records that the hooks run with are not the ones that the person accepted on this machine, by a sync or by hand: " +
		strings.Join(o.files, ", ") + "; so xp runs no hook and writes nothing; run xp setup, which shows what changed and asks: the person decides, and nobody accepts for them"
}

// rootOfHooks answers by its name what each file in a folder has. Any of those at the root may be the configuration of
// a hook, or a program that one runs. The .gitignore is of git only.
func rootOfHooks(folder string) (map[string][]byte, error) {
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files := map[string][]byte{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || entry.Name() == ".gitignore" {
			continue
		}
		if files[entry.Name()], err = os.ReadFile(filepath.Join(folder, entry.Name())); err != nil {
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
func (s Store) RefuseOtherHooks() error { return s.refuseOtherHooks(s.root) }

func (s Store) refuseOtherHooks(folder string) error {
	if !s.checks {
		return nil
	}
	now, err := rootOfHooks(folder)
	if _, isThere := now[hooksFile]; err != nil || !isThere {
		return err
	}
	accepted, err := rootOfHooks(s.git(acceptedHooks))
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
	now, err := rootOfHooks(s.root)
	base, baseErr := rootOfHooks(s.git(acceptedHooks))
	before, beforeErr := rootOfHooks(s.git(shownHooks))
	if err := errors.Join(err, baseErr, beforeErr); err != nil {
		return Shown{}, err
	}
	if len(base) == 0 {
		base = map[string][]byte{hooksFile: []byte(defaultHooks), markdownFile: []byte(defaultMarkdown)}
	}
	different := differentIn(now, base)
	if len(different) == 0 {
		return Shown{files: now, IsKnown: true}, nil
	}
	if err := s.keepHooks(shownHooks, now); err != nil {
		return Shown{}, err
	}
	var changes strings.Builder
	for _, name := range different {
		text, err := s.showChange(name, base, now)
		if err != nil {
			return Shown{}, err
		}
		changes.WriteString(text)
	}
	return Shown{files: now, Changes: changes.String(), IsKnown: len(differentIn(now, before)) == 0}, nil
}

func (s Store) showChange(name string, before, now map[string][]byte) (string, error) {
	was, existed := before[name]
	is, isThere := now[name]
	file, what := s.git(shownHooks, name), "changed"
	if !existed {
		what = "new"
	} else if !isThere {
		file, what = os.DevNull, "gone"
	}
	title := printableName(name) + ", " + what + ":"
	if !isText(was) || !isText(is) {
		return fmt.Sprintf("%s %d bytes, not text or too large to show\n", title, len(is)), nil
	}
	// The attributes of the repository could have git say only that the files differ.
	_, err := s.unlocked().run(was, "diff", "--no-index", "--text", "--no-color", "--no-ext-diff", "--no-textconv", "--", "-", file)
	different, isDifferent := errors.AsType[gitFailure](err)
	if err != nil && (!isDifferent || different.code != 1) {
		return "", err
	}
	_, lines, hasLines := strings.Cut(different.output, "\n@@")
	if !hasLines {
		return title + " 0 bytes\n", nil
	}
	return title + "\n" + printable("@@"+lines), nil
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
	if now, err := rootOfHooks(s.root); err != nil || len(differentIn(now, shown.files)) > 0 {
		return errors.Join(err, errors.New("the files at the root of the records changed after they were shown"))
	}
	if err := s.DownloadHooks(); err != nil {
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
