package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/deprecation"
)

// warnings are of what this run used and goes away, told by run after the command as the other notices.
var warnings []string

func warnOf(going deprecation.GoingAway) {
	if warning := going.Warning(); !slices.Contains(warnings, warning) {
		warnings = append(warnings, warning)
	}
}

func tellWarnings(name string, stderr io.Writer) error {
	var failed []error
	for _, warning := range warnings {
		_, err := fmt.Fprintf(stderr, "%s: Warning: %s\n", name, warning)
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

// goingAway is a command that still works for one release, with a warning, also in its help.
func goingAway(going deprecation.GoingAway, command subcommand) subcommand {
	return func(args []string, stdout io.Writer) error {
		warnOf(going)
		err := command(args, stdout)
		var asked help
		if errors.As(err, &asked) {
			asked.note = strings.TrimSpace(going.Warning() + ". " + asked.note)
			return asked
		}
		return err
	}
}

// flagsGoingAway are marked on the flag itself and read after the parse, so that the flag keeps its value, and with it its
// type and default in the help.
var flagsGoingAway = map[*flag.Flag]deprecation.GoingAway{}

// goingAwayFlag makes the flag named name of flags still work for one release, with a warning when it is given.
func goingAwayFlag(flags *flag.FlagSet, name, inPlaceOf, removedIn string) {
	defined := flags.Lookup(name)
	defined.Usage += "; goes away in xp " + removedIn + ", use " + inPlaceOf + " in its place"
	flagsGoingAway[defined] = deprecation.GoingAway{What: "--" + name, InPlaceOf: inPlaceOf, RemovedIn: removedIn}
}

func warnOfFlagsGiven(flags *flag.FlagSet) {
	flags.Visit(func(given *flag.Flag) {
		if going, goes := flagsGoingAway[given]; goes {
			warnOf(going)
		}
	})
}

// oneFlagWith answers the name of the flag that takes the place of each, when each goes away and flags has that one, or
// else the name of each.
func oneFlagWith(flags *flag.FlagSet, each *flag.Flag) string {
	going, goes := flagsGoingAway[each]
	if !goes {
		return each.Name
	}
	if inPlace, isAFlag := strings.CutPrefix(going.InPlaceOf, "--"); isAFlag && flags.Lookup(inPlace) != nil {
		return inPlace
	}
	return each.Name
}
