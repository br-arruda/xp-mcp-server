package config

import (
	"io/fs"
	"os"
	"testing"
)

// LockThatCannotBeOpened has the lock of the folder fail to open, as on Windows, where it is a file inside a
// folder that cannot be written.
func LockThatCannotBeOpened(t *testing.T) {
	usual := openLock
	openLock = func(path string) (*os.File, error) {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	t.Cleanup(func() { openLock = usual })
}
