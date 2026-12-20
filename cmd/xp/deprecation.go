package main

import (
	"flag"
	"io"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
)

// warnings are of what this run used and goes away, told by run after the command as the other notices.
var warnings []string

func warnOf(going deprecation.GoingAway) {
	if warning := going.Warning(); !slices.Contains(warnings, warning) {
		warnings = append(warnings, warning)
	}
}

// goingAway is a command that still works for one release, with a warning.
func goingAway(going deprecation.GoingAway, command subcommand) subcommand {
	return func(args []string, stdout io.Writer) error {
		warnOf(going)
		return command(args, stdout)
	}
}

// goingAwayFlag makes the flag named name of flags still work for one release, with a warning when it is given.
func goingAwayFlag(flags *flag.FlagSet, name, inPlaceOf, removedIn string) {
	defined := flags.Lookup(name)
	going := deprecation.GoingAway{What: "--" + name, InPlaceOf: inPlaceOf, RemovedIn: removedIn}
	defined.Usage += "; goes away in xp " + removedIn + ", use " + inPlaceOf + " in its place"
	warned := warnedValue{Value: defined.Value, going: going}
	defined.Value = warned
	if yesOrNo, ok := warned.Value.(interface{ IsBoolFlag() bool }); ok && yesOrNo.IsBoolFlag() {
		defined.Value = warnedYesOrNo{warned}
	}
}

type warnedValue struct {
	flag.Value
	going deprecation.GoingAway
}

func (w warnedValue) Set(given string) error {
	warnOf(w.going)
	return w.Value.Set(given)
}

// warnedYesOrNo is of a flag given with no value, as the package flag takes one that says so.
type warnedYesOrNo struct{ warnedValue }

func (warnedYesOrNo) IsBoolFlag() bool { return true }
