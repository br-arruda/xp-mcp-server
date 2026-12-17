package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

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

func editSettingsFlags(flags *flag.FlagSet) (project *string, output *outputFormat, change *core.SettingsChange, programs map[string]string) {
	project, output = settingsFlags(flags)
	change = &core.SettingsChange{}
	flags.StringVar(&change.Storage, "storage", "", "where the artifact lives: repository or local")
	flags.StringVar(&change.Path, "path", "", "relative to the root of the repository, or to the folder of the project among the records when the storage is local; the spikes take none when it is local")
	flags.StringVar(&change.LanguageMode, "mode", "", "the language of the records: repository for the predominant language of the "+
		"repository, user for the language of the user, fixed for the one named with --language")
	flags.StringVar(&change.Language, "language", "", "the name of the language, only with --mode fixed; kept as written")
	flags.StringVar(&change.Heading, "heading", "", "the text of the heading a section has in the files, without the marks")
	return project, output, change, programsFlag(flags)
}

const languageArgument = "language"

func editSettings(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit settings", flag.ContinueOnError)
	project, output, change, programs := editSettingsFlags(flags)
	arguments := []string{"<artifact>|language|<section>"}
	if err := parseFlags(flags, args, arguments); err != nil {
		return err
	}
	if len(programs) > 0 {
		if flags.NArg() > 0 || *project != "" || *change != (core.SettingsChange{}) {
			return misuse{"--program is of this host, so it takes no project, no argument and no flag but --output"}
		}
		return confirmPrograms(programs, *output, stdout)
	}
	if flags.NArg() == 0 {
		return misuse{"needs <artifact> with --storage and --path, language with --mode, or <section> with --heading, or --program alone"}
	}
	if err := checkCount(flags.Args(), arguments); err != nil {
		return err
	}
	switch {
	case flags.Arg(0) == languageArgument:
		if change.Storage != "" || change.Path != "" || change.Heading != "" {
			return misuse{"language takes --mode, and --language when the mode is fixed, and no other flag"}
		}
	case change.Heading != "":
		change.Section = flags.Arg(0)
	default:
		change.Artifact = flags.Arg(0)
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	read, err := workspace.ReadSettings(*project)
	if err != nil {
		return err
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

func writeSettings(w io.Writer, settings core.Settings) error {
	err := writeTable(w, func(out *printer) {
		out.printf("Project %s\n\nRecords: %s\n\nARTIFACT\tSTORAGE\tPATH\tRESOLVED\n", settings.Project, settings.Records)
		for _, destination := range settings.Storage {
			out.printf("%s\t%s\t%s\t%s\n", destination.Artifact, destination.Storage, destination.Path, destination.Resolved)
		}
	})
	if err != nil {
		return err
	}
	language := settings.Language.Mode
	if settings.Language.Language != "" {
		language += ", " + settings.Language.Language
	}
	err = writeTable(w, func(out *printer) {
		out.printf("\nLanguage of the records: %s\n\nSECTION\tHEADING\n", language)
		for _, section := range slices.Sorted(maps.Keys(settings.Sections)) {
			out.printf("%s\t%s\n", section, settings.Sections[section])
		}
		writeProblems(out, settings.Problems)
	})
	if err != nil {
		return err
	}
	return writeTable(w, func(out *printer) {
		out.printf("\n")
		writePrograms(out, settings.Programs)
	})
}
