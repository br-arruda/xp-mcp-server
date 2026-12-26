//go:build unix

package inuse_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
)

func TestWhatTheSystemRefusesToChangeIsNamedWithItsWordsAndWhenToTryAgain(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	written, target := twoFiles(t)
	folder, moved := filepath.Dir(target), filepath.Join(t.TempDir(), "moved.md")
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	const end = `, and the system says "permission denied", so nothing was written; try again once it can be changed`
	for name, refused := range map[string]struct {
		change func() error
		want   string
	}{
		"Replace":   {func() error { return inuse.Replace(written, target, nil) }, target + " could not be changed" + end},
		"Move":      {func() error { return inuse.Move(target, moved, nil) }, target + " could not be moved to " + moved + end},
		"Remove":    {func() error { return inuse.Remove(target, nil) }, target + " could not be changed" + end},
		"RemoveAll": {func() error { return inuse.RemoveAll(folder) }, folder + " could not be changed" + end},
	} {
		err := refused.change()
		if err == nil || err.Error() != refused.want || !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s() error = %v, want %q", name, err, refused.want)
		}
		checkContent(t, target, "before")
	}
}

func TestADiskThatIsReadOnlyAndAFileThatIsBusyAreRefusalsOfTheSystemAndAnotherFailureIsNot(t *testing.T) {
	for reason, isRefusal := range map[syscall.Errno]bool{syscall.EROFS: true, syscall.EBUSY: true, syscall.EPERM: true, syscall.ENOENT: false, syscall.ENOTEMPTY: false} {
		err := inuse.Refused("record.md", &os.PathError{Op: "rename", Path: "record.md", Err: reason})
		if _, _, stopped := inuse.Stopped(err); stopped != isRefusal || !errors.Is(err, reason) {
			t.Errorf("of %v Refused() = %v, want the file named: %v", reason, err, isRefusal)
		}
	}
}
