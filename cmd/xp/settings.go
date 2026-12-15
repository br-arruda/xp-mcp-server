package main

import (
	"errors"
	"flag"
	"io"
	"text/tabwriter"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func settingsFlags(flags *flag.FlagSet) (project *string, output *outputFormat) {
	return projectFlag(flags), outputFlag(flags)
}

func showSettings(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("show settings", flag.ContinueOnError)
	project, output := settingsFlags(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	settings, err := workspace.ReadSettings(*project)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, settings, func() error { return writeSettings(stdout, settings) })
}

func writeSettings(w io.Writer, settings core.Settings) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\nARTIFACT\tSTORAGE\tPATH\tRESOLVED\n", settings.Project)
	for _, destination := range settings.Storage {
		out.printf("%s\t%s\t%s\t%s\n", destination.Artifact, destination.Storage, destination.Path, destination.Resolved)
	}
	return errors.Join(out.err, table.Flush())
}
