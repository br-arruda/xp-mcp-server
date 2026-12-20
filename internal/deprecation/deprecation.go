// Package deprecation says of a command, a flag or a tool that goes away what takes its place and the release that
// removes it, so that whoever uses it has one release to change, at the command line and at the server alike.
package deprecation

// GoingAway is what still works for one release, with a warning.
type GoingAway struct {
	What, InPlaceOf, RemovedIn string
}

func (g GoingAway) Warning() string {
	return g.What + " goes away in xp " + g.RemovedIn + "; use " + g.InPlaceOf + " in its place"
}
