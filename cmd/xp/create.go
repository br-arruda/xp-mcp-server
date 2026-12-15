package main

import (
	"flag"
	"fmt"
	"io"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

var creations = map[string]subcommand{
	"project":   createProject,
	"iteration": createIteration,
}

func create(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return misuse{"needs project, iteration, story or spike"}
	}
	if slices.Contains(helpFlags, args[0]) {
		return flag.ErrHelp
	}
	if creations[args[0]] == nil {
		return misuse{fmt.Sprintf("unknown kind %q; use project, iteration, story or spike", args[0])}
	}
	return creations[args[0]](args[1:], stdout)
}

func createProject(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create project", flag.ContinueOnError)
	if err := parse(flags, args, "<label>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	project, err := workspace.CreateProject(flags.Arg(0))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Project %q created.\n", project.Label)
	return err
}

func createIteration(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create iteration", flag.ContinueOnError)
	project := flags.String("project", "", "label of the project")
	if err := parse(flags, args, "<label>", "<title>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	iteration, err := workspace.CreateIteration(core.NewIteration{Project: *project, Label: flags.Arg(0), Title: flags.Arg(1)})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Iteration %q created.\n", iteration.Label)
	return err
}
