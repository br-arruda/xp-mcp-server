package inuse_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func twoFiles(t *testing.T) (written, target string) {
	t.Helper()
	folder := t.TempDir()
	written, target = filepath.Join(folder, "new"), filepath.Join(folder, "record.md")
	if err := errors.Join(os.WriteFile(written, []byte("after"), 0o600), os.WriteFile(target, []byte("before"), 0o600)); err != nil {
		t.Fatal(err)
	}
	return written, target
}

func checkContent(t *testing.T, file, want string) {
	t.Helper()
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s = %q (%v), want %q", file, got, err, want)
	}
}

func TestOnWindowsAFileThatAnotherProgramHoldsBrieflyIsReplacedOnceItIsFree(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	t.Cleanup(inuse.Hold(target, 3))
	if err := inuse.Replace(written, target, nil); err != nil {
		t.Fatalf("Replace() error = %v", err)
	}
	checkContent(t, target, "after")
}

func TestOnWindowsAFileHeldPastTheLimitIsNamedAndLeftAsItWas(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	t.Cleanup(inuse.Hold(target, math.MaxInt))
	started := time.Now()
	err := inuse.Replace(written, target, nil)
	if took := time.Since(started); took < time.Second || took > 10*time.Second {
		t.Errorf("Replace() gave up after %v, want about 2s", took)
	}
	if err == nil || !strings.Contains(err.Error(), target+" is in use by another program, so nothing was written; try again") {
		t.Errorf("Replace() error = %v, want one that names %s, says nothing was written and to try again", err, target)
	}
	if !errors.Is(err, syscall.Errno(32)) {
		t.Errorf("Replace() error = %v, want the one of the system kept", err)
	}
	checkContent(t, target, "before")
	checkContent(t, written, "after")
}

func TestOnWindowsAFolderHeldBrieflyIsMovedAndAFileRemovedOnceFree(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	moved := filepath.Join(filepath.Dir(target), "moved.md")
	t.Cleanup(inuse.Hold(target, 2))
	if err := inuse.Move(target, moved, nil); err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	checkContent(t, moved, "before")
	t.Cleanup(inuse.Hold(written, 2))
	if err := inuse.Remove(written, nil); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Lstat(written); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there (%v)", written, err)
	}
}

func TestOnWindowsAnotherFailureIsNotTriedAgain(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	_, target := twoFiles(t)
	started := time.Now()
	err := inuse.Replace(filepath.Join(t.TempDir(), "none"), target, nil)
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "in use") || time.Since(started) > time.Second {
		t.Errorf("Replace() of nothing = %v after %v, want the error of the system at once", err, time.Since(started))
	}
	checkContent(t, target, "before")
}

func TestOutsideWindowsNothingIsTriedAgain(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	written, target := twoFiles(t)
	t.Cleanup(inuse.Hold(target, 1))
	err := inuse.Replace(written, target, nil)
	if !errors.Is(err, syscall.Errno(32)) || strings.Contains(err.Error(), "in use") {
		t.Errorf("Replace() error = %v, want the error of the system as it is", err)
	}
	if err := inuse.Replace(written, target, nil); err != nil {
		t.Fatalf("Replace() error = %v", err)
	}
	checkContent(t, target, "after")
}

func TestOnWindowsAFileThatCannotBeChangedIsSaidWithTheReasonOfTheSystemAndNotAsOpen(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	t.Cleanup(inuse.Deny(target, math.MaxInt))

	err := inuse.Replace(written, target, nil)

	want := target + " could not be changed, and the system says " + strconv.Quote(syscall.Errno(5).Error()) +
		": another program may have it open, or it may be read only or in a folder that an antivirus protects, so nothing " +
		"was written; try again once it can be changed"
	if err == nil || err.Error() != want || !errors.Is(err, syscall.Errno(5)) {
		t.Errorf("Replace() error = %v, want %q", err, want)
	}
	checkContent(t, target, "before")
}

func TestOnWindowsTheFileIsLookedAtBeforeEachNewTryAndLeftAloneOnceItChanged(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	moved, changed := filepath.Join(filepath.Dir(target), "moved.md"), errors.New("changed")
	for name, change := range map[string]func(inuse.Look) error{
		"Replace": func(look inuse.Look) error { return inuse.Replace(written, target, look) },
		"Move":    func(look inuse.Look) error { return inuse.Move(target, moved, look) },
		"Remove":  func(look inuse.Look) error { return inuse.Remove(target, look) },
	} {
		release := inuse.Hold(target, 2)
		looks := 0
		err := change(func() error {
			if looks++; looks == 2 {
				return changed
			}
			return nil
		})
		release()
		if _, _, stopped := inuse.Stopped(err); !stopped || !errors.Is(err, changed) || looks != 2 {
			t.Errorf("%s() error = %v after %d looks, want what the second look said and the file named", name, err, looks)
		}
		checkContent(t, target, "before")
		checkContent(t, written, "after")
	}
}

func TestOnWindowsAFileThatCannotBeReadEitherIsWaitedForAsLong(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	t.Cleanup(inuse.Hold(target, 1))
	looks := 0
	if err := inuse.Replace(written, target, func() error {
		if looks++; looks < 3 {
			return &os.PathError{Op: "open", Path: target, Err: syscall.Errno(32)}
		}
		return nil
	}); err != nil {
		t.Fatalf("Replace() error = %v", err)
	}
	checkContent(t, target, "after")
}

func TestAFileIsNotReplacedBeforeALookThatPassed(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	written, target := twoFiles(t)
	changed, looks := errors.New("changed"), 0
	err := inuse.Replace(written, target, func() error {
		if looks++; looks == 1 {
			return &os.PathError{Op: "open", Path: target, Err: syscall.Errno(32)}
		}
		return changed
	})
	if !errors.Is(err, changed) || looks != 2 {
		t.Errorf("Replace() error = %v after %d looks, want what the second look said", err, looks)
	}
	checkContent(t, target, "before")
}
