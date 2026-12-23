package program_test

import (
	"context"
	"os/exec"
	"testing"
	"unsafe"

	"github.com/br-arruda/xp-mcp-server/internal/program"
	"golang.org/x/sys/windows"
)

func TestOnWindowsNoProgramThatXPStartsOpensAConsoleWindow(t *testing.T) {
	for name, cmd := range map[string]*exec.Cmd{
		"git":               program.Command(context.Background(), "git", "--version"),
		program.PreCommit:   program.Command(context.Background(), program.PreCommit, "--version"),
		"the version of xp": program.AskedForItsVersion(context.Background(), `C:\tools\xp.exe`),
	} {
		attributes := cmd.SysProcAttr
		if attributes == nil || attributes.CreationFlags&windows.CREATE_NO_WINDOW == 0 || !attributes.HideWindow {
			t.Errorf("%s is started with %+v, want it with no console window and hidden", name, attributes)
		}
	}
}

// Windows is asked about the job of this process itself: nothing of another process is looked at.
func TestOnWindowsTheFirstProgramThatXPCallsPutsXPInAJobThatEndsWhatItStarts(t *testing.T) {
	program.Command(context.Background(), "git", "--version")

	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	err := windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil)
	const want = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if got := limits.BasicLimitInformation.LimitFlags; err != nil || got&want != want {
		t.Errorf("after a program was called, the job of this process has the limits %#x (%v), want one that ends with it "+
			"all that it starts, and that an editor may leave", got, err)
	}
}
