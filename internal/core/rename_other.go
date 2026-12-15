//go:build !linux

package core

import (
	"errors"
	"io/fs"
	"os"
)

// Without a rename that refuses to replace, a file that appears between the check and the rename
// is overwritten; the window is that short.
func renameNoReplace(from, to string) error {
	_, err := os.Lstat(to)
	if err == nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrExist}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(from, to)
}
