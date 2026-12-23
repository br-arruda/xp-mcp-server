// Package system says whether xp serves a person on Windows, where the lines to paste are for PowerShell, the skill is
// copied, the folder says of no file that it can be executed and a program is known by its name without .exe in any case.
package system

import (
	"path/filepath"
	"runtime"
	"strings"
)

// windows is a variable so that a test on another system can see what a person on Windows gets.
var windows = runtime.GOOS == "windows"

// Windows answers whether the person is on Windows.
func Windows() bool { return windows }

// Pretend has xp serve a person on Windows, or on another system, until the function it answers is called; only
// tests call it, and never two at once.
func Pretend(onWindows bool) (restore func()) {
	before := windows
	windows = onWindows
	return func() { windows = before }
}

// ProgramName answers the name that a person calls the program at the path by. Windows starts xp.exe for xp and
// XP alike, and takes either slash in a path.
func ProgramName(path string) string {
	if !windows {
		return filepath.Base(path)
	}
	name := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	return strings.TrimSuffix(name, ".exe")
}
