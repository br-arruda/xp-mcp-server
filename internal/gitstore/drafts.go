package gitstore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const draftsFolder = ".drafts"

// NewDraft creates a file in the folder that git does not see, at the root of the repository, with a name
// that os.CreateTemp makes from the pattern.
func (s Store) NewDraft(pattern string) (file *os.File, err error) {
	folder := filepath.Join(s.root, draftsFolder)
	if err := s.locked(func(w writer) error { return errors.Join(w.open(), w.ignoreDrafts()) }); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	return os.CreateTemp(folder, pattern)
}

// The file where git has what to ignore only in this host is also of the person.
func (w writer) ignoreDrafts() error {
	const line = "/" + draftsFolder + "/"
	file := w.git("info", "exclude")
	held, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(held)
	if slices.Contains(strings.Split(text, "\n"), line) {
		return nil
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(text+line+"\n"), 0o600))
}
