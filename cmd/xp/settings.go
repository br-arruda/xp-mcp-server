package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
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

func editSettingsFlags(flags *flag.FlagSet) (project *string, output *outputFormat, change *core.SettingsChange) {
	project, output = settingsFlags(flags)
	change = &core.SettingsChange{}
	flags.StringVar(&change.Storage, "storage", "", "where the artifact lives: repository or local; only local for item_texts")
	flags.StringVar(&change.Path, "path", "", "relative to the root of the repository, or to the local folder of the project when the storage is local")
	flags.StringVar(&change.LanguageMode, "mode", "", "the language of the records: repository for the predominant language of the "+
		"repository, user for the language of the user, fixed for the one named with --language")
	flags.StringVar(&change.Language, "language", "", "the name of the language, only with --mode fixed; kept as written")
	return project, output, change
}

func editSettings(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit settings", flag.ContinueOnError)
	project, output, change := editSettingsFlags(flags)
	arguments := []string{"<artifact>|language"}
	if err := parseFlags(flags, args, arguments); err != nil {
		return refusedAsItem(err, args)
	}
	if flags.NArg() == 0 {
		return misuse{"needs <artifact> with --storage and --path, or language with --mode"}
	}
	if err := checkCount(flags.Args(), arguments); err != nil {
		return err
	}
	if flags.Arg(0) == "language" && (change.Storage != "" || change.Path != "") {
		return misuse{"language takes --mode, and --language when the mode is fixed, not --storage or --path"}
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read, err := workspace.ReadSettings(*project)
	if err != nil {
		return err
	}
	if flags.Arg(0) != "language" {
		change.Artifact = flags.Arg(0)
	}
	change.Project = *project
	settings, err := changeReadSettings(workspace, read, *change)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, settings, func() error {
		if err := writeSettings(stdout, settings); err != nil || settings.Moved == "" {
			return err
		}
		return printf(stdout, "\n%s\n", settings.Moved)()
	})
}

func changeReadSettings(workspace core.Workspace, read core.Settings, change core.SettingsChange) (core.Settings, error) {
	change.Version = read.Version
	settings, err := workspace.ChangeSettings(change)
	var stale core.StaleSettings
	if !errors.As(err, &stale) {
		return settings, err
	}
	var shown strings.Builder
	if err := writeSettings(&shown, stale.Current); err != nil {
		return core.Settings{}, err
	}
	return core.Settings{}, fmt.Errorf("the settings of project %q changed since they were read, and nothing was changed; "+
		"these are the settings now:\n%s", stale.Current.Project, strings.TrimSuffix(shown.String(), "\n"))
}

// A flag of a story or a spike given to "settings" alone is someone reaching a story or a spike with that label.
func refusedAsItem(err error, args []string) error {
	var wrongUse misuse
	items := flag.NewFlagSet("edit", flag.ContinueOnError)
	editFlags(items)
	if !errors.As(err, &wrongUse) || parseFlags(items, args, nil) != nil {
		return err
	}
	return misuse{`"settings" alone edits the settings of the project, which take no flag of a story or a spike; ` +
		`a story or a spike labeled settings is edited with its type, as in "xp edit story --title <title> settings"`}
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
	language := settings.Language.Mode
	if settings.Language.Language != "" {
		language += ", " + settings.Language.Language
	}
	return printf(w, "\nLanguage of the records: %s\n", language)()
}
