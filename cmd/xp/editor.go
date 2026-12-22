package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/editor"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const draftNote = "What is in the editor is in .drafts, in the folder of the records, until it is written."

// texts has what is in the editor, by the path of each file from the one that was opened. A file opened alone
// has an empty path.
type texts map[string]core.File

// editing is one use of the editor, of a file or of a folder.
type editing struct {
	opened texts
	// What is in the editor, such as "story 3", and how to do without an editor.
	named, otherwise string
	draft            func() (path string, err error)
	// Only what it keeps of what was saved counts; without it, all does.
	keep func(saved texts) (texts, error)
	// It settles with the person, before the text is compared, what only they can decide. What it answers goes to
	// the files.
	settle func(path string, saved texts) (texts, error)
	write  func(saved texts) (printed func() error, err error)
	stdout io.Writer
	editor editor.Editor
}

// The text the person saved is kept in its file whenever it is not written, so that it is never lost.
func (e editing) run() (err error) {
	if e.editor, err = chosenEditor(); errors.Is(err, editor.ErrNone) {
		return fmt.Errorf("%w, or %s", err, e.otherwise)
	}
	if err != nil {
		return err
	}
	path, err := e.draft()
	if err != nil {
		return err
	}
	if err := putTexts(path, nil, e.opened); err != nil {
		return err
	}
	text, refused := e.opened, error(nil)
	for {
		saved, err := e.open(path, text, refused)
		switch {
		case errors.Is(err, errGone) && refused == nil:
			return fmt.Errorf("%w\nNothing was written", err)
		case errors.Is(err, errGone):
			// The text that was refused has no other copy.
			if failed := putTexts(path, nil, text); failed != nil {
				return errors.Join(err, failed)
			}
			return keptText(err, path)
		case err != nil:
			return keptText(err, path)
		case maps.Equal(saved, e.opened):
			_, err := fmt.Fprintf(e.stdout, "Nothing changed in %s; nothing was written.\n", e.named)
			return errors.Join(err, removeDraft(path, saved))
		case refused != nil && maps.Equal(saved, text):
			return keptText(refused, path)
		}
		printed, err := e.write(saved)
		if err == nil {
			return errors.Join(printed(), removeDraft(path, saved))
		}
		if !corrects(err) || !canAsk() {
			return keptText(err, path)
		}
		text, refused = saved, err
	}
}

// chosenEditor answers the editor only when it can be started, before anything is written for it.
func chosenEditor() (editor.Editor, error) {
	chosen, err := core.Editor()
	if err != nil {
		return editor.Editor{}, err
	}
	return chosen, chosen.Startable()
}

func corrects(err error) bool {
	_, ofFile := errors.AsType[core.NotAccepted](err)
	_, ofFolder := errors.AsType[core.NotAcceptedIn](err)
	return ofFile || ofFolder
}

// It ends with what was in the editor, a file or a folder.
var errGone = errors.New("was gone when the editor closed")

func keptText(refusal error, path string) error {
	return fmt.Errorf("%v\nNothing was written; your text is kept in %s", refusal, path)
}

// open answers what was saved without the lines of the reasons, which leave the files too.
func (e editing) open(path string, text texts, refused error) (texts, error) {
	reasons := reasonsOf(refused, e.named)
	shown := maps.Clone(text)
	for file, reason := range reasons {
		shown[file] = core.File{Text: reason + text[file].Text}
	}
	if err := putTexts(path, text, shown); err != nil {
		return nil, err
	}
	if _, inFolder := reasons[""]; !inFolder && refused != nil {
		if _, err := fmt.Fprintf(errorOutput, "%s was not written. What to correct is at the top of: %s\n",
			capitalized(e.named), strings.Join(slices.Sorted(maps.Keys(reasons)), ", ")); err != nil {
			return nil, err
		}
	}
	run, err := e.editor.Command(context.Background(), path)
	if err != nil {
		return nil, err
	}
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, fileOf(e.stdout), os.Stderr
	started := time.Now()
	failed := run.Run()
	if failed != nil {
		failed = fmt.Errorf("the editor failed: %w", failed)
	}
	saved, err := e.read(path, reasons)
	if failed == nil && maps.Equal(saved, text) && time.Since(started) < atOnce && canAsk() {
		failed = waitForEnter(path)
		saved, err = e.read(path, reasons)
	}
	if err = errors.Join(failed, err); err != nil || e.settle == nil {
		return saved, err
	}
	settled, err := e.settle(path, saved)
	if err != nil {
		return nil, err
	}
	return settled, putTexts(path, saved, settled)
}

// read takes the reasons out of the files too.
func (e editing) read(path string, reasons map[string]string) (texts, error) {
	saved := texts{}
	err := filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && file == path && entry.Type() != e.opens() {
			return fs.ErrNotExist
		}
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		name, _ := filepath.Rel(path, file)
		if name == "." {
			name = ""
		}
		name = filepath.ToSlash(name)
		executable := err == nil && info.Mode()&0o100 != 0
		if system.Windows() {
			executable = e.opened.isExecutable(name)
		}
		saved[name] = core.File{Text: string(content), Executable: executable}
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("the %s %w", e.kind(), errGone)
	}
	if err != nil {
		return nil, err
	}
	clean := withoutReasons(saved, reasons)
	if err := putTexts(path, saved, clean); err != nil || e.keep == nil {
		return clean, err
	}
	return e.keep(clean)
}

var inIteration = regexp.MustCompile(`^it\d+/`)

// isExecutable answers whether the file opened at the place was, or else the one in the same spike of another
// iteration: Windows keeps no mode in the copy, so a file goes on as git had it, and a new one cannot be executed.
func (t texts) isExecutable(name string) bool {
	if opened, isThere := t[name]; isThere {
		return opened.Executable
	}
	moved := inIteration.ReplaceAllString(name, "")
	for other, opened := range t {
		if opened.Executable && inIteration.MatchString(other) && inIteration.ReplaceAllString(other, "") == moved {
			return true
		}
	}
	return false
}

func (e editing) kind() string {
	if e.opens() == fs.ModeDir {
		return "folder"
	}
	return "file"
}

// opens answers the type of the draft. With another, such as a link, the draft is gone.
func (e editing) opens() fs.FileMode {
	if _, alone := e.opened[""]; alone {
		return 0
	}
	return fs.ModeDir
}

// putTexts writes only what is not there as it should be, so that an editor that is still open sees no other
// change.
func putTexts(path string, there, wanted texts) error {
	for file, content := range wanted {
		if now, isThere := there[file]; isThere && now == content {
			continue
		}
		if err := writeInDraft(path, file, content); err != nil {
			return err
		}
	}
	for file := range there {
		if _, stays := wanted[file]; !stays {
			if err := removeFromDraft(path, file); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeDraft takes out what was read from the draft, and says what the person has there besides it.
func removeDraft(path string, read texts) error {
	if err := putTexts(path, read, nil); err != nil {
		return err
	}
	var left, folders []string
	err := filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		name, _ := filepath.Rel(path, file)
		switch {
		case err != nil:
			return err
		case entry.Name() == ".git":
			left = append(left, name)
			if entry.IsDir() {
				return fs.SkipDir
			}
		case entry.IsDir():
			folders = append(folders, name)
		default:
			left = append(left, name)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// What is not empty stays.
	for _, folder := range slices.Backward(folders) {
		_ = removeFromDraft(path, folder)
	}
	if len(left) == 0 {
		return nil
	}
	// By the names that the files have among the records, as the editor showed them.
	for at, name := range left {
		left[at] = filepath.ToSlash(name)
	}
	_, err = fmt.Fprintf(errorOutput, "Warning: left out, because they are not records or git ignores them, and kept in %s: %s\n", path, strings.Join(left, ", "))
	return err
}

// Less than it takes to read an item and leave, and more than an editor with a window takes to start. One that
// did not wait may have nothing saved yet, and its text would be taken for one with no change.
const atOnce = 3 * time.Second

func waitForEnter(path string) error {
	if _, err := fmt.Fprintln(errorOutput, "The editor returned at once, with nothing changed. When you have saved and closed "+path+
		`, press Enter here (with an editor that waits, such as "codium --wait", there is no need to).`); err != nil {
		return err
	}
	if _, err := readLine(os.Stdin); err != nil {
		return fmt.Errorf("nobody pressed Enter: %w", err)
	}
	return nil
}

const reasonMark = "# xp: "

// reasonsOf answers the lines that go above each text, so that they can be read also when its fields are broken.
func reasonsOf(refused error, named string) map[string]string {
	if refused == nil {
		return nil
	}
	all, inFolder := errors.AsType[core.NotAcceptedIn](refused)
	if !inFolder {
		return map[string]string{"": reasonOf(refused, named)}
	}
	reasons := map[string]string{}
	for file, wrong := range all {
		reasons[file] = reasonOf(wrong, named)
	}
	return reasons
}

func reasonOf(refused error, named string) string {
	lines := strings.Split(refused.Error(), "\n")
	if wrong, _ := errors.AsType[core.NotAccepted](refused); wrong != nil {
		lines = strings.Split(wrong.Below(len(lines)+1).Error(), "\n")
	}
	return reasonMark + named + " was not written. Correct this and save, or close it as it is to leave, with your text kept. These lines are taken out.\n" +
		reasonMark + strings.Join(lines, "\n"+reasonMark) + "\n"
}

// A file with its reason may have been moved or copied.
func withoutReasons(saved texts, reasons map[string]string) texts {
	clean := maps.Clone(saved)
	for file, content := range saved {
		for other, reason := range reasons {
			if file != other {
				content.Text = strings.Replace(content.Text, reason, "", 1)
			}
		}
		if reason, had := reasons[file]; had {
			content.Text = withoutReason(content.Text, reason)
		}
		clean[file] = content
	}
	return clean
}

// The person may have written above the reason, or on it.
func withoutReason(saved, reason string) string {
	if above, below, whole := strings.Cut(saved, reason); whole {
		return above + below
	}
	for strings.HasPrefix(saved, reasonMark) {
		_, saved, _ = strings.Cut(saved, "\n")
	}
	return saved
}
