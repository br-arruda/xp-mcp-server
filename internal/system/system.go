// Package system says whether xp serves a person on Windows, where the lines to paste are for PowerShell, the skill is
// copied and the hooks of the records are not offered yet.
package system

import "runtime"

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
