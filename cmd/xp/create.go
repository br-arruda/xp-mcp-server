package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

var creations = map[string]subcommand{
	"project":   createProject,
	"iteration": createIteration,
	"story":     createStory,
	"spike":     createSpike,
}

var create = byType(creations, "project, iteration, story or spike")

func byType(types map[string]subcommand, names string) subcommand {
	return func(args []string, stdout io.Writer) error {
		if len(args) == 0 {
			return misuse{"needs " + names}
		}
		if slices.Contains(helpFlags, args[0]) {
			return flag.ErrHelp
		}
		if types[args[0]] == nil {
			return misuse{fmt.Sprintf("unknown kind %q; use %s", args[0], names)}
		}
		return types[args[0]](args[1:], stdout)
	}
}

func withLabelNote(err error) error {
	var asked help
	if errors.As(err, &asked) {
		asked.note = "A label cannot be a word of the command line; the refusal lists them."
		return asked
	}
	return err
}

func createProject(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create project", flag.ContinueOnError)
	output := outputFlag(flags)
	if err := parse(flags, args, labelArgument); err != nil {
		return withLabelNote(err)
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	project, err := workspace.CreateProject(flags.Arg(0))
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, project, printf(stdout, "Project %q created.\n", project.Label))
}

func createIteration(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create iteration", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	if err := parse(flags, args, labelArgument, "<title>"); err != nil {
		return withLabelNote(err)
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	iteration, err := workspace.CreateIteration(core.NewIteration{Project: *project, Label: flags.Arg(0), Title: flags.Arg(1)})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, iteration, printf(stdout, "Iteration %q created.\n", iteration.Label))
}

func createStory(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create story", flag.ContinueOnError)
	document := map[string]any{}
	storyFlags(flags, document)
	return createItem(flags, args, document, stdout, core.Workspace.CreateStory)
}

func createSpike(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create spike", flag.ContinueOnError)
	document := map[string]any{}
	spikeFlags(flags, document)
	return createItem(flags, args, document, stdout, core.Workspace.CreateSpike)
}

func createItem(flags *flag.FlagSet, args []string, document map[string]any, stdout io.Writer,
	create func(core.Workspace, core.NewItem) (core.Item, error)) error {
	project := projectFlag(flags)
	iteration := flags.String("iteration", "", "label of the iteration it goes to, at its end")
	output := outputFlag(flags)
	if err := parse(flags, args, labelArgument, "<title>"); err != nil {
		return withLabelNote(err)
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	item, err := create(workspace, core.NewItem{
		Project: *project, Iteration: *iteration, Label: flags.Arg(0), Title: flags.Arg(1), Document: document,
	})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item,
		printf(stdout, "%s %q created in iteration %q.\n", capitalized(item.Type), item.Label, item.Iteration))
}

func storyFlags(flags *flag.FlagSet, document map[string]any) {
	listFlag(flags, document, "criterion", "acceptance_criteria", "an acceptance criterion; repeat the flag for each")
	flags.Func("points", "estimate of the story, one of "+core.StoryPointScale, func(value string) error {
		points, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return errors.New("use one of " + core.StoryPointScale)
		}
		document["points"] = points
		return nil
	})
	textFlag(flags, document, "theme", "theme", "theme the story belongs to")
	textFlag(flags, document, "origin", "origin", "where the story came from")
}

func spikeFlags(flags *flag.FlagSet, document map[string]any) {
	listFlag(flags, document, "uncertainty", "uncertainties", "an uncertainty the spike answers; repeat the flag for each")
	textFlag(flags, document, "time-box", "time_box", `how long the spike may take, such as "2h" or "30min"`)
}

func listFlag(flags *flag.FlagSet, document map[string]any, name, field, usage string) {
	flags.Func(name, usage, func(value string) error {
		list, _ := document[field].([]any)
		document[field] = append(list, value)
		return nil
	})
}

func textFlag(flags *flag.FlagSet, document map[string]any, name, field, usage string) {
	flags.Func(name, usage, func(value string) error {
		document[field] = value
		return nil
	})
}
