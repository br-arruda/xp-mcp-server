package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// KeepPrograms writes what the person confirmed in the table of the programs, and leaves every other byte of
// the file as it is.
func KeepPrograms(home string, chosen map[string]string, declined []string) error {
	return keep(home, func(before Config, content []byte) (change, bool) {
		want := program.Choice{Kept: maps.Clone(before.Programs.Kept)}
		maps.Copy(want.Kept, chosen)
		changed := maps.Clone(chosen)
		maps.DeleteFunc(changed, func(name, path string) bool { return before.Programs.Kept[name] == path })
		added := slices.DeleteFunc(slices.Clone(declined), func(path string) bool { return slices.Contains(before.Programs.Declined, path) })
		want.Declined = slices.Concat(added, before.Programs.Declined)
		return change{
			table:   "programs",
			byHand:  withPrograms(nil, want.Kept, want.Declined),
			written: withPrograms(content, changed, added),
			isDone: func(after Config) bool {
				return maps.Equal(after.Programs.Kept, want.Kept) && slices.Equal(after.Programs.Declined, want.Declined)
			},
		}, len(changed)+len(added) > 0
	})
}

// change is what is written in one table, and how to tell that it holds what was meant.
type change struct {
	table           string
	byHand, written []byte
	isDone          func(Config) bool
}

func keep(home string, plan func(before Config, content []byte) (change, bool)) error {
	file := fileIn(home)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	// A lock that cannot be taken still lets the person be told what to write.
	held, errOfLock := lockFolder(filepath.Dir(file))
	if errOfLock == nil {
		defer func() { _ = held.Close() }()
	}
	content, err := contentOf(file)
	if err != nil {
		return err
	}
	before, err := parse(file, content, home)
	if err != nil {
		return err
	}
	asked, isNeeded := plan(before, content)
	if !isNeeded {
		return nil
	}
	byHand := fmt.Sprintf("write it yourself in %s:\n%s", file, asked.byHand)
	notKept := func(err error) error { return fmt.Errorf("what was confirmed could not be kept: %w; %s", err, byHand) }
	if errOfLock != nil {
		return notKept(errOfLock)
	}

	// The person may write the same table in ways that are not looked for here.
	after, err := parse(file, asked.written, home)
	if err != nil || !asked.isDone(after) {
		return fmt.Errorf("the table [%s] is not written as xp writes it, so nothing was changed; %s", asked.table, byHand)
	}
	look := func() error {
		now, err := lookAgain(file)
		if err == nil && !bytes.Equal(now, content) {
			return errSavedMeanwhile
		}
		return err
	}
	err = replace(file, asked.written, look)
	if errors.Is(err, errSavedMeanwhile) {
		return fmt.Errorf("%s %w", file, errSavedMeanwhile)
	}
	if err != nil {
		return notKept(err)
	}
	return nil
}

// What to write by hand was made from what the file had before the save, and could undo it, so it is not said.
var errSavedMeanwhile = errors.New("was changed while xp was writing it, so nothing was written; the same command, run again, writes in what is there now")

// lookAgain is a variable so that a test can deny it for a moment, as an antivirus on Windows does.
var lookAgain = contentOf

// openLock opens what is locked for a folder.
var openLock = lock.OpenFolder

// The folder is what is locked, because the file is replaced. The system frees the lock when the process ends.
func lockFolder(path string) (*os.File, error) {
	folder, err := openLock(path)
	if err != nil {
		return nil, err
	}
	if err := lock.Take(folder, lock.Alone); err != nil {
		return nil, errors.Join(err, folder.Close())
	}
	return folder, nil
}

var (
	nextTable = regexp.MustCompile(`(?m)^[ \t]*\[`)
	listStart = regexp.MustCompile(`(?m)^[ \t]*declined[ \t]*=[ \t]*\[`)
)

// inTable gives the lines of one table to who changes them, and puts before them the lines that are new.
func inTable(content []byte, name string, change func(lines []byte) (added []string, changed []byte)) []byte {
	end := "\n"
	if bytes.Contains(content, []byte("\r\n")) {
		end = "\r\n"
	}
	place := regexp.MustCompile(`(?m)^[ \t]*\[[ \t]*` + name + `[ \t]*\][^\n]*(\n|\z)`).FindIndex(content)
	if place == nil {
		content = endLine(content, end)
		if len(content) > 0 {
			content = append(content, end...)
		}
		content = append(content, "["+name+"]"+end...)
		place = []int{0, len(content)}
	}
	head, rest := endLine(content[:place[1]:place[1]], end), content[place[1]:]
	tail := []byte(nil)
	if next := nextTable.FindIndex(rest); next != nil {
		rest, tail = rest[:next[0]], rest[next[0]:]
	}
	added, rest := change(rest)
	for _, line := range added {
		head = append(head, line+end...)
	}
	return slices.Concat(head, rest, tail)
}

func withPrograms(content []byte, chosen map[string]string, declined []string) []byte {
	return inTable(content, "programs", func(rest []byte) (lines []string, _ []byte) {
		for _, name := range slices.Sorted(maps.Keys(chosen)) {
			value := regexp.MustCompile(`(?m)^([ \t]*` + name + `[ \t]*=[ \t]*)("(?:[^"\\\n]|\\.)*"|'[^'\n]*')`).FindSubmatchIndex(rest)
			if value == nil {
				lines = append(lines, name+" = "+quoted(chosen[name]))
				continue
			}
			rest = slices.Concat(rest[:value[4]], []byte(quoted(chosen[name])), rest[value[5]:])
		}
		if list := listStart.FindIndex(rest); list != nil && len(declined) > 0 {
			added := allQuoted(declined)
			if !bytes.HasPrefix(bytes.TrimSpace(rest[list[1]:]), []byte("]")) {
				added += ", "
			}
			rest = slices.Concat(rest[:list[1]], []byte(added), rest[list[1]:])
		} else if len(declined) > 0 {
			lines = append(lines, "declined = ["+allQuoted(declined)+"]")
		}
		return lines, rest
	})
}

func endLine(content []byte, end string) []byte {
	if len(content) == 0 || bytes.HasSuffix(content, []byte("\n")) {
		return content
	}
	return append(slices.Clone(content), end...)
}

func allQuoted(paths []string) string {
	all := make([]string, len(paths))
	for n, path := range paths {
		all[n] = quoted(path)
	}
	return strings.Join(all, ", ")
}

// A string of JSON is also one of TOML.
func quoted(text string) string {
	var written bytes.Buffer
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text)
	return strings.TrimSpace(written.String())
}

// replace goes by a file beside the one that is replaced, so that nobody ever reads a half of it. Of a link, it
// is the file it leads to.
func replace(file string, content []byte, look inuse.Look) error {
	mode := fs.FileMode(0o600)
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real
		info, err := os.Stat(file)
		if err != nil {
			return err
		}
		mode = info.Mode().Perm()
	}
	beside, err := os.CreateTemp(filepath.Dir(file), ".config.toml-*")
	if err != nil {
		return inuse.Refused(file, err)
	}
	_, err = beside.Write(content)
	err = errors.Join(err, beside.Chmod(mode), beside.Sync(), beside.Close())
	if err == nil {
		err = inuse.Replace(beside.Name(), file, look)
	}
	if err != nil {
		return errors.Join(err, os.Remove(beside.Name()))
	}
	return nil
}
