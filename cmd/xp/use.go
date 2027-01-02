package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func useProject(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("use", flag.ContinueOnError)
	ofOrganization(flags)
	output := outputFlag(flags)
	isCleared := flags.Bool("clear", false, "take the default of this folder away; it goes with no project")
	err := parseFlags(flags, args, []string{"[<project>]"})
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Makes the project, with its organization, the default of this folder, which is the whole checkout, or the worktree, where you are, or that very folder when it is in no git repository; it is kept on this machine, and nothing is written in the code. A command that names another organization passes over it. " +
			"With no project it says which one a command here is of, and why. " +
			"The project of a command is the one of --project, or else the one of the variable XP_PROJECT, the default of the folder, or the only one that has the repository."
		return asked
	}
	if err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return misuse{"takes at most one <project>"}
	}
	if *isCleared && flags.NArg() > 0 {
		return misuse{"--clear takes the default away, and so goes with no <project>"}
	}
	if flags.NArg() == 1 && flags.Arg(0) == "" {
		return invalidValue{"the label of the project is empty; leave it out to see which one a command here is of"}
	}
	if *isCleared {
		workingDir, err := os.Getwd()
		if err != nil {
			return err
		}
		cleared, had, err := core.ClearDefault(workingDir)
		if err != nil {
			return err
		}
		says := "%s had no default project.\n"
		if had {
			says = "%s has no default project any more.\n"
		}
		return writeRecord(stdout, *output, cleared, printf(stdout, says, cleared.Folder))
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	if flags.NArg() == 0 {
		used, err := workspace.ReadUsedProject()
		if err != nil {
			return sayHowToChoose(used, err)
		}
		return writeRecord(stdout, *output, used, printf(stdout, "Project %q of the organization %q, %s.\n", used.Project, used.Organization, whereFrom(used)))
	}
	used, err := workspace.UseProject(flags.Arg(0))
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, used, func() error {
		out := printer{w: stdout}
		out.printf("Project %q of the organization %q is now the default of %s.\n", used.Project, used.Organization, used.Folder)
		if used.OverriddenBy != "" {
			out.printf("The variable XP_PROJECT is set and comes first: here it is still project %q.\n", used.OverriddenBy)
		}
		if used.PassedOverBy != "" {
			out.printf("The variable XP_ORGANIZATION is set and comes first: here a command is still of the organization %q.\n", used.PassedOverBy)
		}
		return out.err
	})
}

// sayHowToChoose is for a command that takes no --project. The variable comes before a default.
func sayHowToChoose(used core.UsedProject, err error) error {
	refused, is := errors.AsType[core.ArgumentError](err)
	if !is {
		return err
	}
	choice := "run xp use <project>"
	if used.From == core.FromVariable {
		choice = "give --project to each command"
	}
	return errors.New(strings.Replace(strings.Replace(err.Error(), core.OrUse, "", 1), "give "+core.ArgumentError{Argument: refused.Argument}.Error(), choice, 1))
}

func whereFrom(used core.UsedProject) string {
	switch used.From {
	case core.FromVariable:
		return "from the variable XP_PROJECT"
	case core.FromFolder:
		return "the default of " + used.Folder
	}
	return "the only one of this repository"
}
