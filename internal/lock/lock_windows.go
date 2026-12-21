package lock

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// A lock of Windows refuses the bytes it covers to who reads or writes them through another handle, so it covers
// one byte that no file reaches.
const farPastTheEnd = 0x7fffffff

func take(file *os.File, mode Mode, wait bool) error {
	var flags uint32
	if mode == Alone {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	if !wait {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{OffsetHigh: farPastTheEnd})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrHeld
	}
	return err
}

const lockOfAFolder = ".xp-lock"

// OpenFolder opens what Take and Try lock for the folder at path. Windows locks no folder, so it is a file inside
// it, which stays there: one that another process has open cannot be removed.
func OpenFolder(path string) (*os.File, error) {
	return os.OpenFile(filepath.Join(path, lockOfAFolder), os.O_RDWR|os.O_CREATE, 0o600)
}
