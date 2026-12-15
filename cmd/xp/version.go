package main

import (
	"fmt"
	"io"
)

const versionFlag = "--version"

// Set at build time with -ldflags "-X main.version=... -X main.commit=... -X main.date=...", the names
// GoReleaser sets by default, so that a release needs no configuration of its own for them.
var version, commit, date string

func printVersion(name string) subcommand {
	return func(_ []string, stdout io.Writer) error {
		_, err := fmt.Fprintln(stdout, name+" "+buildDescription())
		return err
	}
}

func buildDescription() string {
	return fmt.Sprintf("%s (commit %s, built %s)", version, commit, date)
}
