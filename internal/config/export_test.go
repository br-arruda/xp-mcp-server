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

// BeforeEachLook has a test act, or deny the reading, before each time that the file is compared again.
func BeforeEachLook(t *testing.T, act func(look int) error) {
	usual, looks := lookAgain, 0
	lookAgain = func(file string) ([]byte, error) {
		looks++
		if err := act(looks); err != nil {
			return nil, err
		}
		return usual(file)
	}
	t.Cleanup(func() { lookAgain = usual })
}
