package core

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// The tests set it to answer as a filesystem without the flag does.
var renameat2 = unix.Renameat2

// 9p, NFS and eCryptfs answer that they do not support the flag; there the rename checks first, as on
// the other platforms.
func renameNoReplace(from, to string) error {
	err := renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.ENOTSUP) {
		return renameIfAbsent(from, to)
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
