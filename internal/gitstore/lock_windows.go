package gitstore

import (
	"errors"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A snapshot of the system names each process, its number and the number of the one that started it, and nothing that
// only the memory of the process holds.
// It is a call of the system where tasklist.exe would be a program to start, and one whose output is translated.
func runningProcesses() ([]process, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	var running []process
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		running = append(running, process{name: windows.UTF16ToString(entry.ExeFile[:]), id: entry.ProcessID, parent: entry.ParentProcessID})
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return running, nil
}

// What cannot be listed is taken for alive, so that nobody is told that it ended.
func lives(id int) bool {
	running, err := processes()
	return err != nil || slices.ContainsFunc(running, func(one process) bool { return int(one.id) == id })
}
