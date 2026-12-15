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

func editSettingsFlags(flags *flag.FlagSet) (project *string, output *outputFormat, storage, path *string) {
	project, output = settingsFlags(flags)
	storage = flags.String("storage", "", "where the artifact lives: repository or local; only local for item_texts")
	path = flags.String("path", "", "relative to the root of the repository, or to the local folder of the project when the storage is local")
	return project, output, storage, path
}

func editSettings(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit settings", flag.ContinueOnError)
	project, output, storage, path := editSettingsFlags(flags)
	if err := parse(flags, args, "<artifact>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read, err := workspace.ReadSettings(*project)
	if err != nil {
		return err
	}
	settings, err := workspace.ChangeSettings(core.SettingsChange{
		Project: *project, Artifact: flags.Arg(0), Storage: *storage, Path: *path, Version: read.Version,
	})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, settings, func() error {
		if err := writeSettings(stdout, settings); err != nil {
			return err
		}
		return printf(stdout, "\n%s\n", settings.Moved)()
	})
}

func writeSettings(w io.Writer, settings core.Settings) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	out := printer{w: table}
	out.printf("Project %s\n\nARTIFACT\tSTORAGE\tPATH\tRESOLVED\n", settings.Project)
	for _, destination := range settings.Storage {
		out.printf("%s\t%s\t%s\t%s\n", destination.Artifact, destination.Storage, destination.Path, destination.Resolved)
	}
	if err := errors.Join(out.err, table.Flush()); err != nil {
		return err
	}
	return printf(w, "\nLanguage of the records: %s\n", settings.Language.Mode)()
}
