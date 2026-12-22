// Package inuse puts a file of xp in its place, or takes one away, also while another program has it open for a moment
// on Windows, where an antivirus, an indexer or an editor that opens a file without letting it be deleted keeps it from
// being replaced or removed. Elsewhere a file that is open is replaced as any other, and nothing is tried again.
package inuse

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// Such programs hold a file for some tenths of a second. A write waits under the lock of the records, so another
// command waits as long, and a file that stays open is one that the person has to close.
const (
	limit = 2 * time.Second
	pause = 50 * time.Millisecond
)

// Windows answers ERROR_SHARING_VIOLATION, or ERROR_ACCESS_DENIED when the file is the one that is replaced.
var whileOpen = []error{syscall.Errno(32), syscall.Errno(5)}

// Replace puts written in the place of target.
func Replace(written, target string) error {
	return whenFree(target, "rename", func() error { return os.Rename(written, target) })
}

// Move takes from, a file or a folder, to a place where nothing is.
func Move(from, to string) error {
	return whenFree(from, "rename", func() error { return os.Rename(from, to) })
}

// Remove takes file away.
func Remove(file string) error {
	return whenFree(file, "remove", func() error { return os.Remove(file) })
}

// RemoveAll takes folder away with all that it holds.
func RemoveAll(folder string) error {
	return whenFree(folder, "remove", func() error { return os.RemoveAll(folder) })
}

// Held answers the file that a failure found in use, so that a caller that wrote other files before it can say so.
func Held(err error) (file string, held bool) {
	failure, held := errors.AsType[inUse](err)
	return failure.file, held
}

type inUse struct {
	file string
	err  error
}

func (e inUse) Error() string {
	return fmt.Sprintf("%s is in use by another program, so nothing was written; try again once it is closed", e.file)
}

func (e inUse) Unwrap() error { return e.err }

func whenFree(file, operation string, change func() error) error {
	err := tried(file, operation, change)
	if !system.Windows() {
		return err
	}
	for until := time.Now().Add(limit); isOpen(err); {
		if time.Now().After(until) {
			return inUse{file: file, err: err}
		}
		time.Sleep(pause)
		err = tried(file, operation, change)
	}
	return err
}

func isOpen(err error) bool {
	for _, open := range whileOpen {
		if errors.Is(err, open) {
			return true
		}
	}
	return false
}

var (
	holding sync.Mutex
	held    = map[string]int{}
)

func tried(file, operation string, change func() error) error {
	holding.Lock()
	tries := held[filepath.Clean(file)]
	if tries > 0 {
		held[filepath.Clean(file)] = tries - 1
	}
	holding.Unlock()
	if tries > 0 {
		return &os.PathError{Op: operation, Path: file, Err: syscall.Errno(32)}
	}
	return change()
}

// Hold has the next tries to replace, move or remove file fail as on Windows while another program has it open, until
// the function it answers is called; only tests call it.
func Hold(file string, tries int) (release func()) {
	holding.Lock()
	defer holding.Unlock()
	held[filepath.Clean(file)] = tries
	return func() {
		holding.Lock()
		defer holding.Unlock()
		delete(held, filepath.Clean(file))
	}
}
