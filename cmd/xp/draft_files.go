package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// parentInDraft opens the folder of a file of the draft, or of the draft itself, whose file is empty. No link on the
// way is followed, because a person may have put there one to files of their own: what is below a link is not in the
// draft, and one that is in the place of a folder to create gives its place.
func parentInDraft(path, file string, creates bool) (parent *os.Root, name string, err error) {
	parts := strings.Split(filepath.Join(filepath.Base(path), filepath.FromSlash(file)), string(filepath.Separator))
	if parent, err = os.OpenRoot(filepath.Dir(path)); err != nil {
		return nil, "", err
	}
	for _, part := range parts[:len(parts)-1] {
		folder, err := folderIn(parent, part, creates)
		if err = errors.Join(err, parent.Close()); err != nil {
			return nil, "", err
		}
		parent = folder
	}
	return parent, parts[len(parts)-1], nil
}

func folderIn(parent *os.Root, name string, creates bool) (*os.Root, error) {
	found, err := parent.Lstat(name)
	if creates && err == nil && found.Mode()&fs.ModeSymlink != 0 {
		err = errors.Join(parent.Remove(name), fs.ErrNotExist)
	}
	if creates && errors.Is(err, fs.ErrNotExist) {
		if err = parent.Mkdir(name, 0o700); err == nil {
			found, err = parent.Lstat(name)
		}
	}
	if err != nil {
		return nil, err
	}
	if !found.IsDir() && creates {
		return nil, fmt.Errorf("%s is not a folder, and what is brought back goes in one; give it another name", filepath.Join(parent.Name(), name))
	}
	if !found.IsDir() {
		return nil, fs.ErrNotExist
	}
	folder, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	// A link may have taken its place since it was looked at.
	if opened, err := folder.Stat("."); err != nil || !os.SameFile(found, opened) {
		return nil, errors.Join(err, folder.Close(), fmt.Errorf("%s was changed at the same time", filepath.Join(parent.Name(), name)))
	}
	return folder, nil
}

// The rename takes the place of a link, where a write would follow it.
func writeInDraft(path, file string, content core.File) (err error) {
	parent, name, err := parentInDraft(path, file, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	mode := fs.FileMode(0o600)
	if content.Executable {
		mode = 0o700
	}
	written := ".xp-" + rand.Text()
	to, err := parent.OpenFile(written, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = to.WriteString(content.Text)
	if err = errors.Join(err, to.Close()); err == nil {
		err = parent.Rename(written, name)
	}
	if err != nil {
		return errors.Join(err, parent.Remove(written))
	}
	return nil
}

func removeFromDraft(path, file string) error {
	parent, name, err := parentInDraft(path, file, false)
	if err == nil {
		err = errors.Join(parent.Remove(name), parent.Close())
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
