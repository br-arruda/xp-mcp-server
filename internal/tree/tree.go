// Package tree runs a program together with all that it starts, the tree of its processes, so that none of it is left
// at work where xp no longer knows of it: past the limit of the command, or after an xp that was killed.
package tree

// Limit is what is done to the tree of a command when its context ends.
type Limit int

const (
	// NoLimit is for a command whose context never ends.
	NoLimit Limit = iota
	// Kill ends the whole tree at once.
	Kill
	// AskThenKill asks the whole tree to end, where the system has a way to ask, and kills what is left of it once
	// the command returned.
	AskThenKill
)
