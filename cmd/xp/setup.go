package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/program"
)

type hooksAnswer struct {
	accept, decline bool
	// The command without the answer, to run it again.
	command string
}

func setUpRecords(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	project, output := settingsFlags(flags)
	var answer hooksAnswer
	flags.BoolVar(&answer.accept, "accept-hooks", false, "install the hooks on this machine with no question; only with the yes of the person")
	flags.BoolVar(&answer.decline, "decline-hooks", false, "install no hooks on this machine, and ask nothing")
	if err := parse(flags, args); err != nil {
		return err
	}
	if answer.accept && answer.decline {
		return misuse{"give only one of --accept-hooks and --decline-hooks"}
	}
	answer.command = "xp setup"
	if *project != "" {
		answer.command += " --project " + *project
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	if answer.decline {
		workspace = workspace.WithoutHooks()
	}
	setup, err := workspace.SetUp(*project)
	if err != nil {
		return err
	}
	// What was done before the hooks is told also when they fail.
	refused := answer.settle(&setup)
	return errors.Join(writeRecord(stdout, *output, setup, func() error { return writeSetup(stdout, setup, refused == nil) }), refused)
}

func (a hooksAnswer) settle(setup *core.Setup) error {
	if a.decline {
		return setup.DeclineHooks()
	}
	if has, err := setup.HasHooks(); has || err != nil {
		return err
	}
	found, err := core.FindProgram(program.PreCommit)
	if err != nil {
		return err
	}
	if why, err := a.whatPrevents(setup, found); err != nil {
		return err
	} else if why != "" {
		return a.cannot(setup, why)
	}
	about, err := setup.AboutTheHooks()
	if err != nil {
		return err
	}
	command := a.command + " --accept-hooks"
	if a.accept && !setup.AreKnown() {
		return fmt.Errorf("%s\nThe hooks were not accepted, because the person did not see this yet. Only with their yes to it: %s", about, command)
	}
	if !a.accept && !canAsk() {
		if found.Kept == "" {
			command = howToConfirm(found) + " && " + command
		}
		setup.Left = append(setup.Left, about+"\nThe hooks were not installed, because there is no terminal to ask at. To install them, only with the yes of the person: "+command)
		return nil
	}
	if !a.accept {
		if accepted, err := askYesOrNo(about + "\nInstall them on this machine? [y/N] "); err != nil {
			return err
		} else if !accepted {
			return setup.DeclineHooks()
		}
	}
	if err := confirmPreCommit(found); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(os.Stderr, "Installing the hooks; the first time takes some minutes."); err != nil {
		return err
	}
	if err := setup.AcceptHooks(); err != nil {
		return fmt.Errorf("%w\ntry again with: %s", err, a.command)
	}
	return nil
}

func (a hooksAnswer) whatPrevents(setup *core.Setup, found program.Finding) (string, error) {
	why, err := setup.WhyNoHooks()
	if err != nil {
		return "", err
	}
	// What xp writes goes through the hooks that the person accepts also when git does not run them.
	if why != "" && !setup.HaveOthers() {
		return why + ", and run " + a.command + " again", nil
	}
	if found.State == program.Missing {
		return a.withoutPreCommit(found), nil
	}
	return "", nil
}

// cannot fails only for who said yes, because the rest was done.
func (a hooksAnswer) cannot(setup *core.Setup, text string) error {
	if a.accept {
		return errors.New(text)
	}
	setup.Left = append(setup.Left, text)
	return nil
}

func (a hooksAnswer) withoutPreCommit(found program.Finding) string {
	if found.Kept != "" {
		return "the hooks were not installed: " + found.Err().Error()
	}
	return "there is no pre-commit on this machine, so the hooks were not installed; install it, as with pipx install pre-commit or brew install pre-commit " +
		"(https://pre-commit.com/#install), and run " + a.command + " again"
}

func confirmPreCommit(found program.Finding) error {
	if found.State != program.InUse || found.Kept != "" {
		return settle(found.Name)
	}
	if !canAsk() {
		return fmt.Errorf("%s was not confirmed on this host yet, so the hooks were not installed; the PATH finds it at %s; "+
			"with the yes of the person, confirm it with: %s; and try again", found.Name, found.Found, howToConfirm(found))
	}
	path, err := ask(found.Name, fmt.Sprintf("Enter confirms the path that was found, or give another.\n%s [%s]: ", found.Name, found.Found),
		map[string]string{"": found.Found})
	if err != nil {
		return err
	}
	return core.ConfirmPrograms(map[string]string{found.Name: path})
}

func howToConfirm(found program.Finding) string {
	return "xp edit settings " + program.Flag(found.Name, found.Found)
}

func writeSetup(stdout io.Writer, setup core.Setup, isWhole bool) error {
	var lines []string
	lines = append(lines, setup.Done...)
	for _, one := range setup.InPlace {
		lines = append(lines, "Already there: "+one)
	}
	for _, one := range setup.Left {
		lines = append(lines, capitalized(one))
	}
	if isWhole && len(setup.Done)+len(setup.Left) == 0 {
		lines = append(lines, "All is in place.")
	}
	_, err := fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	return err
}
