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

// Windows answers ERROR_SHARING_VIOLATION, or ERROR_ACCESS_DENIED when the file is the one that is replaced. The
// second is also its answer for a file that is read only or that an antivirus protects, so it is not said to be open.
const (
	sharingViolation = syscall.Errno(32)
	accessDenied     = syscall.Errno(5)
)

// A Look answers an error when a file is no longer as its caller saw it, or cannot be read. What a person saves while xp
// waits would be lost by the next try, so the file is looked at before each one. It is nil where nobody looks.
type Look func() error

// Replace puts written in the place of target.
func Replace(written, target string, look Look) error {
	return whenFree(target, "rename", look, func() error { return os.Rename(written, target) })
}

// Move takes from, a file or a folder, to a place where nothing is.
func Move(from, to string, look Look) error {
	return whenFree(from, "rename", look, func() error { return os.Rename(from, to) })
}

// Remove takes file away.
func Remove(file string, look Look) error {
	return whenFree(file, "remove", look, func() error { return os.Remove(file) })
}

// RemoveAll takes folder away with all that it holds.
func RemoveAll(folder string) error {
	return whenFree(folder, "remove", nil, func() error { return os.RemoveAll(folder) })
}

// Stopped answers, of a failure past the limit or of a look that failed during the wait, why the file was not changed and when the same command can go on,
// so that a caller that wrote other files before it can say what it wrote.
func Stopped(err error) (cause, when string, stopped bool) {
	failure, stopped := errors.AsType[notFree](err)
	return failure.cause(), failure.when(), stopped
}

type notFree struct {
	file string
	err  error
}

func (e notFree) cause() string {
	if !errors.Is(e.err, accessDenied) {
		return e.file + " is in use by another program"
	}
	return fmt.Sprintf("%s could not be changed, and the system says %q: another program may have it open, or it may be "+
		"read only or in a folder that an antivirus protects", e.file, accessDenied.Error())
}

func (e notFree) when() string {
	if !errors.Is(e.err, accessDenied) {
		return "once it is closed"
	}
	return "once it can be changed"
}

func (e notFree) Error() string { return e.cause() + ", so nothing was written; try again " + e.when() }

func (e notFree) Unwrap() error { return e.err }

func whenFree(file, operation string, look Look, change func() error) error {
	var err error
	if look != nil {
		err = look()
	}
	if err == nil {
		err = tried(file, operation, change)
	}
	if !system.Windows() {
		return err
	}
	for until := time.Now().Add(limit); isOpen(err); {
		if time.Now().After(until) {
			return notFree{file: file, err: err}
		}
		time.Sleep(pause)
		if look != nil {
			// A program that does not let the file be read either is one more reason to wait.
			if seen := look(); isOpen(seen) {
				continue
			} else if seen != nil {
				return errors.Join(notFree{file: file, err: err}, seen)
			}
		}
		err = tried(file, operation, change)
	}
	return err
}

func isOpen(err error) bool { return errors.Is(err, sharingViolation) || errors.Is(err, accessDenied) }

type hold struct {
	tries     int
	err       syscall.Errno
	meanwhile func()
}

var (
	holding sync.Mutex
	held    = map[string]hold{}
)

func tried(file, operation string, change func() error) error {
	holding.Lock()
	now := held[filepath.Clean(file)]
	if now.tries > 0 {
		held[filepath.Clean(file)] = hold{tries: now.tries - 1, err: now.err, meanwhile: now.meanwhile}
	}
	holding.Unlock()
	// Nobody holds open a file that is not there.
	if _, err := os.Lstat(file); now.tries > 0 && err == nil {
		now.meanwhile()
		return &os.PathError{Op: operation, Path: file, Err: now.err}
	}
	return change()
}

// Hold has the next tries to replace, move or remove file fail as on Windows while another program has it open, until
// the function it answers is called; only tests call it.
func Hold(file string, tries int) (release func()) { return HoldWhile(file, tries, func() {}) }

// HoldWhile is Hold with what a person does after each of those tries; only tests call it.
func HoldWhile(file string, tries int, meanwhile func()) (release func()) {
	return holdWith(file, hold{tries: tries, err: sharingViolation, meanwhile: meanwhile})
}

// Deny has the next tries to replace, move or remove file fail as on Windows for a file that cannot be changed, until
// the function it answers is called; only tests call it.
func Deny(file string, tries int) (release func()) {
	return holdWith(file, hold{tries: tries, err: accessDenied, meanwhile: func() {}})
}

func holdWith(file string, as hold) (release func()) {
	holding.Lock()
	defer holding.Unlock()
	held[filepath.Clean(file)] = as
	return func() {
		holding.Lock()
		defer holding.Unlock()
		delete(held, filepath.Clean(file))
	}
}
