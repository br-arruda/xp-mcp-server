package gittest

import (
	"sync"
	"syscall"
	"testing"
)

// OpenAsAnotherProgram opens file as an editor or an antivirus does, which lets others read and write it and nobody
// delete it, until the function it answers or the end of the test closes it.
func OpenAsAnotherProgram(t *testing.T, file string) (closeIt func()) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeIt = func() { once.Do(func() { _ = syscall.CloseHandle(handle) }) }
	t.Cleanup(closeIt)
	return closeIt
}
