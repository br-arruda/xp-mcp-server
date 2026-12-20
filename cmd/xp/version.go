package main

import (
	"fmt"
	"io"
	"runtime/debug"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const versionFlag = "--version"

// developmentBuild opens the description of every build that was not released.
const developmentBuild = "development build"

// Set at build time with -ldflags "-X main.version=... -X main.commit=... -X main.date=...", the names
// GoReleaser sets by default, so that a release needs no configuration of its own for them.
var version, commit, date string

func printVersion(name string) subcommand {
	return func(args []string, stdout io.Writer) error {
		if len(args) > 0 {
			return misuse{"unexpected argument " + args[0]}
		}
		_, err := fmt.Fprintln(stdout, name+" "+buildDescription()+", "+records.UpToModel())
		return err
	}
}

func buildDescription() string {
	if version == "" {
		info, _ := debug.ReadBuildInfo()
		return developmentDescription(info)
	}
	return fmt.Sprintf("%s (commit %s, built %s)", version, commit, date)
}

// Go embeds the commit and the state of the tree in what go build and go install make inside a checkout,
// and leaves them out with -buildvcs=false and in a test binary.
func developmentDescription(info *debug.BuildInfo) string {
	settings := map[string]string{}
	if info != nil {
		for _, setting := range info.Settings {
			settings[setting.Key] = setting.Value
		}
	}
	if settings["vcs.revision"] == "" {
		return developmentBuild
	}
	tree := "tree clean"
	if settings["vcs.modified"] == "true" {
		tree = "tree modified"
	}
	return fmt.Sprintf("%s (commit %s, %s)", developmentBuild, settings["vcs.revision"], tree)
}
