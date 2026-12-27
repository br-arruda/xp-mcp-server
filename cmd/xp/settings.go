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
	return writeRecord(stdout, *output, settings, inMarkdown(stdout, func(w io.Writer) error { return writeSettings(w, settings) }))
}

func editSettingsFlags(flags *flag.FlagSet) (project *string, output *outputFormat, change *core.SettingsChange, programs map[string]string) {
	project, output = settingsFlags(flags)
	change = &core.SettingsChange{}
	flags.StringVar(&change.Storage, "storage", "", "where the artifact lives: repository or local")
	flags.StringVar(&change.Path, "path", "", "relative to the root of the repository, or to the folder of the project among the records when the storage is local; the spikes take none when it is local")
	flags.StringVar(&change.LanguageMode, "mode", "", "the language of the records: repository for the predominant language of the "+
		"repository, user for the language of the user, fixed for the one named with --language; or, of the worktrees, used when several writers may work at once, each in a git worktree of its own, or none; or, of the visibility, public when who reads the code can open the records too, or private; or, of the citations, when the texts for others, as a commit or a pull request, cite an item: when_public for only when the records are public, always or never")
	flags.StringVar(&change.Language, "language", "", "the name of the language, only with --mode fixed; kept as written")
	flags.StringVar(&change.Heading, "heading", "", "the text of the heading a section has in the files, without the marks")
	return project, output, change, programsFlag(flags)
}

const (
	languageArgument   = "language"
	worktreesArgument  = "worktrees"
	visibilityArgument = "visibility"
	citationsArgument  = "citations"
)

// The settings of one word, with the words that each takes.
var modesOf = map[string]string{
	worktreesArgument:  "used or none",
	visibilityArgument: "private or public",
	citationsArgument:  "when_public, always or never",
}

func editSettings(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit settings", flag.ContinueOnError)
	project, output, change, programs := editSettingsFlags(flags)
	arguments := []string{"<artifact>|language|worktrees|visibility|citations|<section>"}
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
		return misuse{"needs <artifact> with --storage and --path, language, worktrees, visibility or citations with --mode, or <section> with --heading, or --program alone"}
	}
	if err := checkCount(flags.Args(), arguments); err != nil {
		return err
	}
	switch {
	case flags.Arg(0) == languageArgument:
		if change.Storage != "" || change.Path != "" || change.Heading != "" {
			return misuse{"language takes --mode, and --language when the mode is fixed, and no other flag"}
		}
	case modesOf[flags.Arg(0)] != "":
		mode := change.LanguageMode
		if *change != (core.SettingsChange{LanguageMode: mode}) || mode == "" {
			return misuse{flags.Arg(0) + " takes --mode, " + modesOf[flags.Arg(0)] + ", and no other flag"}
		}
		*change = map[string]core.SettingsChange{
			worktreesArgument: {Worktrees: mode}, visibilityArgument: {Visibility: mode}, citationsArgument: {Citations: mode},
		}[flags.Arg(0)]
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
	return writeRecord(stdout, *output, settings, inMarkdown(stdout, func(w io.Writer) error {
		if err := writeSettings(w, settings); err != nil || settings.Moved == "" {
			return err
		}
		return printf(w, "\n%s\n", inline(settings.Moved))()
	}))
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
		"these are the settings now:\n%s", stale.Current.Project, strings.TrimSuffix(visible(shown.String()), "\n"))
}

func writeSettings(w io.Writer, settings core.Settings) error {
	out := printer{w: w}
	out.printf("# Project %s\n\n", inline(settings.Project))
	out.field("Records", settings.Records)
	var destinations, headings [][]string
	for _, one := range settings.Storage {
		destinations = append(destinations, []string{one.Artifact, one.Storage, one.Path, one.Resolved})
	}
	out.table([]string{"ARTIFACT", "STORAGE", "PATH", "RESOLVED"}, destinations)
	language := settings.Language.Mode
	if settings.Language.Language != "" {
		language += ", " + settings.Language.Language
	}
	out.printf("\n")
	out.field("Language of the records", language)
	out.field("Worktrees", settings.Worktrees)
	out.field("Visibility of the records", settings.Visibility)
	out.field("Citations of items", settings.Citations+", so the texts for others "+settings.TextsForOthers)
	for _, section := range slices.Sorted(maps.Keys(settings.Sections)) {
		headings = append(headings, []string{section, settings.Sections[section]})
	}
	out.table([]string{"SECTION", "HEADING"}, headings)
	writeProblems(&out, settings.Problems)
	writePrograms(&out, settings.Programs)
	writeEditor(&out, settings.Editor)
	return out.err
}

func writeEditor(out *printer, chosen core.HostEditor) {
	shown := "none"
	if len(chosen.Command) > 0 {
		words := make([]string, len(chosen.Command))
		for n, word := range chosen.Command {
			words[n] = word
			if strings.ContainsAny(word, " \t") {
				words[n] = `"` + word + `"`
			}
		}
		shown = strings.Join(words, " ")
	}
	if chosen.From != "" {
		shown += ", from " + chosen.From
	}
	out.printf("\n")
	out.field("Editor", shown)
	if chosen.Problem != "" {
		out.printf("\n%s\n", inline(chosen.Problem))
	}
}
