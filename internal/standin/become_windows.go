package standin

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// become runs the program in the place of the stand-in and ends as it ends: Windows has no way to leave a process to
// another program.
func become(program string, args []string) int {
	return runInItsPlace(program, args, &streams{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr})
}

// endWhatStillRuns ends each process that still runs the program at the path, and waits until it is gone. Windows
// removes no file that a process runs, and the folder of a test goes when the test ends: a stand-in whose caller was
// killed may still be at work then, and one that was killed before it ran its first line stays for ever.
func endWhatStillRuns(path string) {
	program, err := os.Stat(path)
	if err != nil {
		return
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), filepath.Base(path)) || entry.ProcessID == uint32(os.Getpid()) {
			continue
		}
		process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, entry.ProcessID)
		if err != nil {
			continue
		}
		// The system may name the same file by a longer path than the test does.
		if runs, err := os.Stat(imageOf(process)); err == nil && os.SameFile(program, runs) && windows.TerminateProcess(process, 1) == nil {
			_, _ = windows.WaitForSingleObject(process, windows.INFINITE)
		}
		_ = windows.CloseHandle(process)
	}
}

func imageOf(process windows.Handle) string {
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(process, 0, &name[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:size])
}
