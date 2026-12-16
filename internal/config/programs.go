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
	"syscall"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// KeepPrograms writes what the person confirmed in the table of the programs, and leaves every other byte of
// the file as it is.
func KeepPrograms(home string, chosen map[string]string, declined []string) error {
	file := fileIn(home)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	lock, err := lockFolder(filepath.Dir(file))
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	content, err := contentOf(file)
	if err != nil {
		return err
	}
	before, err := parse(file, content, home)
	if err != nil {
		return err
	}
	want := program.Choice{Kept: maps.Clone(before.Programs.Kept)}
	maps.Copy(want.Kept, chosen)
	changed := maps.Clone(chosen)
	maps.DeleteFunc(changed, func(name, path string) bool { return before.Programs.Kept[name] == path })
	added := slices.DeleteFunc(slices.Clone(declined), func(path string) bool { return slices.Contains(before.Programs.Declined, path) })
	want.Declined = slices.Concat(added, before.Programs.Declined)
	if len(changed) == 0 && len(added) == 0 {
		return nil
	}
	byHand := fmt.Sprintf("write it yourself in %s:\n%s", file, tableOf(want))

	written := withPrograms(content, changed, added)
	// The person may write the same table in ways that are not looked for here.
	after, err := parse(file, written, home)
	if err != nil || !maps.Equal(after.Programs.Kept, want.Kept) || !slices.Equal(after.Programs.Declined, want.Declined) {
		return fmt.Errorf("the table [programs] is not written as xp writes it, so nothing was changed; %s", byHand)
	}
	if err := replace(file, written); err != nil {
		return fmt.Errorf("what was confirmed could not be kept: %w; %s", err, byHand)
	}
	return nil
}

// The folder is what is locked, because the file is replaced, and one more file would be left among those of
// the person. The system frees the lock when the process ends.
func lockFolder(path string) (*os.File, error) {
	folder, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	for {
		err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX)
		if err == nil {
			return folder, nil
		}
		if !errors.Is(err, syscall.EINTR) {
			return nil, errors.Join(err, folder.Close())
		}
	}
}

func tableOf(choice program.Choice) string {
	return string(withPrograms(nil, choice.Kept, choice.Declined))
}

var (
	tableStart = regexp.MustCompile(`(?m)^[ \t]*\[[ \t]*programs[ \t]*\][^\n]*(\n|\z)`)
	nextTable  = regexp.MustCompile(`(?m)^[ \t]*\[`)
	listStart  = regexp.MustCompile(`(?m)^[ \t]*declined[ \t]*=[ \t]*\[`)
)

func withPrograms(content []byte, chosen map[string]string, declined []string) []byte {
	end := "\n"
	if bytes.Contains(content, []byte("\r\n")) {
		end = "\r\n"
	}
	place := tableStart.FindIndex(content)
	if place == nil {
		content = endLine(content, end)
		if len(content) > 0 {
			content = append(content, end...)
		}
		content = append(content, "[programs]"+end...)
		place = []int{0, len(content)}
	}
	head, rest := endLine(content[:place[1]:place[1]], end), content[place[1]:]
	tail := []byte(nil)
	if next := nextTable.FindIndex(rest); next != nil {
		rest, tail = rest[:next[0]], rest[next[0]:]
	}
	var lines strings.Builder
	for _, name := range slices.Sorted(maps.Keys(chosen)) {
		value := regexp.MustCompile(`(?m)^([ \t]*` + name + `[ \t]*=[ \t]*)("(?:[^"\\\n]|\\.)*"|'[^'\n]*')`).FindSubmatchIndex(rest)
		if value == nil {
			lines.WriteString(name + " = " + quoted(chosen[name]) + end)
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
		lines.WriteString("declined = [" + allQuoted(declined) + "]" + end)
	}
	return slices.Concat(head, []byte(lines.String()), rest, tail)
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
func replace(file string, content []byte) error {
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
		return err
	}
	_, err = beside.Write(content)
	err = errors.Join(err, beside.Chmod(mode), beside.Sync(), beside.Close())
	if err == nil {
		err = os.Rename(beside.Name(), file)
	}
	if err != nil {
		return errors.Join(err, os.Remove(beside.Name()))
	}
	return nil
}
