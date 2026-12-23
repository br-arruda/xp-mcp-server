//go:build !windows

package main

import "os"

// obeysSequences is of a console of Windows. Elsewhere a terminal says what it is in TERM.
func obeysSequences(*os.File) bool { return false }
