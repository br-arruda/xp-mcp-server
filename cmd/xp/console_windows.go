package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// obeysSequences is true for a console, which says nothing in TERM. The one of Windows before its Terminal prints the
// sequences of a style as text until it is told to obey them, so it is told here; a file, a pipe and the null device
// have no mode of a console.
func obeysSequences(file *os.File) bool {
	handle := windows.Handle(file.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) != nil {
		return false
	}
	return mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 ||
		windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
