//go:build !windows

package main

import "os"

// obeysSequences is of a console of Windows. Elsewhere a terminal says what it is in TERM.
func obeysSequences(*os.File) bool { return false }

// The null device is also one of characters, and no terminal.
func isDeviceOfAPerson(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}
