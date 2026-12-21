// Package lock keeps the processes of xp out of each other's way with the locks of the system, which frees a lock
// when the process that holds it ends, killed or not, and when the file it was taken on is closed.
package lock

import (
	"errors"
	"os"
)

type Mode int

const (
	Alone Mode = iota
	// Shared is held together with others that share it, and keeps out one that takes the lock alone.
	Shared
)

var ErrHeld = errors.New("another holds the lock")

// Take waits while another holds the lock.
func Take(file *os.File, mode Mode) error { return take(file, mode, true) }

// Try answers ErrHeld at once when another holds the lock.
func Try(file *os.File, mode Mode) error { return take(file, mode, false) }
