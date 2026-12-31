package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/handover"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/system"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

type hooksAnswer struct {
	accept, decline bool
	// The command that asks again about the hooks, with no answer and leaving the skill as it is.
	command string
}

// The parts of setup that --only chooses.
const (
	skillPart = "skill"
	hooksPart = "hooks"
)

func setUpTheMachine(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	ofOrganization(flags)
	output := outputFlag(flags)
	var answer hooksAnswer
	flags.BoolVar(&answer.accept, "accept-hooks", false, "install the hooks on this machine with no question about them; only with the yes of the person")
	flags.BoolVar(&answer.decline, "decline-hooks", false, "install no hooks on this machine, and ask nothing about them")
	only := flags.String("only", "", "set up only one part: "+skillPart+", the skill and its agents, or "+hooksPart+", the repository of the records and its hooks")
	name := skillNameFlag(flags)
	err := parse(flags, args)
	var asked help
	if errors.As(err, &asked) {
		reached := "linked from"
		if system.Windows() {
			reached = "copied into"
		}
		asked.note = "Installs or updates the skill this build carries in ~/.agents/skills/<name>, " + reached + " ~/.claude/skills/<name>, " +
			"with three small skills beside it, <name>-backlog, which sends one idea to the backlog, <name>-contract, which proposes rules for the contract, and <name>-wave, which runs several fronts of work in parallel, " +
			"and its agents <name>-writer and <name>-reviewer in ~/.claude/agents and ~/.codex/agents; a folder, a link or an agent that xp did not write is never replaced. " +
			"Then it asks about the programs that xp calls and that you did not confirm on this machine yet, clones the records of the organization from the remote that ~/.config/xp/config.toml names, or creates them, or completes the ones that are here, and asks about its hooks on this machine. " +
			"Run again, it says what was already in place and what it changed. " +
			"At its end it lists what only the person can do, with what to paste: the server registered in Claude Code and in Codex, and xp declared in mise; it never writes there."
		return asked
	}
	if err != nil {
		return err
	}
	if err := checkParts(flags, *only, answer); err != nil {
		return err
	}
	if err := checkSkillName(*name); err != nil {
		return err
	}
	answer.command = setupCommand()
	var skill core.Setup
	var failed error
	if *only != hooksPart {
		failed = installSkill(*name, &skill)
	}
	setup := skill
	if *only != skillPart {
		// The records are a part that may be left for later only when nothing was asked of them.
		required := *only == hooksPart || answer.accept || answer.decline || givenOrganization != ""
		records, reached, err := setUpProgramsAndRecords(answer, required)
		if !reached && *only == hooksPart {
			return err
		}
		setup = records
		setup.Done, setup.InPlace, setup.Left = append(skill.Done, records.Done...), append(skill.InPlace, records.InPlace...), append(skill.Left, records.Left...)
		failed = errors.Join(failed, err)
	}
	if *only == "" {
		setup.ForThePerson = whatOnlyThePersonDoes()
	}
	// What was done before a failure is told also when it fails.
	return errors.Join(writeRecord(stdout, *output, setup, func() error { return writeSetup(stdout, setup, failed == nil) }), failed)
}

// setupCommand is the command that asks again about the hooks, which leaves the skill as it is.
func setupCommand() string {
	command := "xp setup --only " + hooksPart
	if givenOrganization != "" {
		command += " --" + organizationFlag + " " + givenOrganization
	}
	return command
}

// checkParts refuses a flag of the part that --only leaves out.
func checkParts(flags *flag.FlagSet, only string, answer hooksAnswer) error {
	if only != "" && only != skillPart && only != hooksPart {
		return invalidValue{fmt.Sprintf("--only %q is not a part of setup: give %s or %s", only, skillPart, hooksPart)}
	}
	if answer.accept && answer.decline {
		return misuse{"give only one of --accept-hooks and --decline-hooks"}
	}
	var leftOut error
	flags.Visit(func(given *flag.Flag) {
		switch {
		case only == skillPart && slices.Contains([]string{"accept-hooks", "decline-hooks", organizationFlag, shortOfOrganization}, given.Name):
			leftOut = misuse{"--" + given.Name + " is of the records, which --only " + skillPart + " leaves out"}
		case only == hooksPart && given.Name == "skill-name":
			leftOut = misuse{"--skill-name is of the skill, which --only " + hooksPart + " leaves out"}
		}
	})
	return leftOut
}

// setUpProgramsAndRecords has the programs confirmed first, because the records need git.
func setUpProgramsAndRecords(answer hooksAnswer, required bool) (core.Setup, bool, error) {
	if err := core.RefuseRecordsOfBefore(); err != nil {
		return core.Setup{}, false, err
	}
	left, says, err := confirmOrLeave()
	if err != nil {
		return core.Setup{}, false, err
	}
	open := openToWrite
	if slices.ContainsFunc(left, func(one program.Finding) bool { return one.Name == "git" }) {
		// To open to write asks about a git that cannot be used before it is confirmed.
		open = openWorkspace
	}
	setup, reached, err := setUpRecords(open, answer, required)
	if len(left) > 0 {
		setup.Left = append([]string{says}, setup.Left...)
	}
	return setup, reached, err
}

// setUpRecords answers whether it reached the repository of the records, to tell what it did there. Where
// nothing says the organization, and only when it is not required, it tells how to have the records.
func setUpRecords(open func() (core.Workspace, error), answer hooksAnswer, required bool) (core.Setup, bool, error) {
	workspace, err := open()
	if _, unknown := errors.AsType[core.NoOrganization](err); unknown && !required {
		return core.Setup{Left: []string{"the records were not set up, because nothing says their organization; in a repository of its code, or with " +
			"--organization, xp setup creates them, or brings those of another machine when their remote is in ~/.config/xp/config.toml, " +
			`as remote = "git@example.com:acme/records.git" in the table [organizations.acme]`}}, true, nil
	}
	if err != nil {
		return core.Setup{}, false, err
	}
	if answer.decline {
		workspace = workspace.WithoutHooks()
	}
	setup, err := workspace.SetUp()
	if err != nil {
		return core.Setup{}, false, err
	}
	return setup, true, answer.settle(&setup)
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
		about += "\n"
		if found.Kept == "" {
			about += foundThrough(found)
			command = shell.Both(howToConfirm(found), command)
		}
		setup.Left = append(setup.Left, about+"The hooks were not installed, because there is no terminal to ask at. To install them, only with the yes of the person: "+command)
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
	if _, err := fmt.Fprintln(errorOutput, "Installing the hooks; the first time takes some minutes."); err != nil {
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
	ways := "pipx install pre-commit or brew install pre-commit"
	if system.Windows() {
		ways = "pip install pre-commit"
	}
	return "there is no pre-commit on this machine, so the hooks were not installed; install it, as with " + ways +
		" (https://pre-commit.com/#install), and run " + a.command + " again"
}

func confirmPreCommit(found program.Finding) error {
	if found.State != program.InUse || found.Kept != "" {
		return settle(found.Name)
	}
	if !canAsk() {
		return fmt.Errorf("%s was not confirmed on this host yet, so the hooks were not installed; the PATH finds it at %s; "+
			"with the yes of the person, confirm it with: %s; and try again", found.Name, found.Found, howToConfirm(found))
	}
	path, err := ask(found.Name, "Enter confirms the path that was found, or give another.\n"+pathQuestion(found), map[string]string{"": found.Found})
	if err != nil {
		return err
	}
	return core.ConfirmPrograms(map[string]string{found.Name: path})
}

// whatOnlyThePersonDoes is found by reading where the assistants and mise keep their configuration.
func whatOnlyThePersonDoes() []handover.Step {
	home, _ := userhome.Folder()
	machine := thisMachine(home)
	// The line names the editor of the system when the one of the person cannot be started.
	if chosen, err := chosenEditor(); err == nil {
		machine.Editor = chosen.Words()
	}
	return machine.Steps()
}

func thisMachine(home string) handover.Machine {
	workingDir, _ := os.Getwd()
	return handover.Machine{
		Home: home, CodexHome: os.Getenv("CODEX_HOME"), Repository: handover.RepositoryOf(workingDir),
		Name: startedAs, Command: commandOfThisProgram(), InPath: inPath,
	}
}

// commandOfThisProgram is its name when the PATH finds this same file by it, so that it goes on working after an update.
func commandOfThisProgram() string {
	called, err := calledFrom()
	if err != nil {
		return startedAs
	}
	if found, err := program.LookPath(startedAs); err == nil && isSameFile(found, called) {
		return startedAs
	}
	return called
}

func isSameFile(one, other string) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}

func inPath(name string) bool {
	_, err := program.LookPath(name)
	return err == nil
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
	for _, step := range setup.ForThePerson {
		if step.State == handover.Unknown {
			lines = append(lines, "It is unknown whether it is needed, because "+step.Why+".")
		}
		lines = append(lines, "To "+step.What+", paste:\n"+indented(step.Command))
	}
	if isWhole && len(setup.Done)+len(setup.Left)+len(setup.ForThePerson) == 0 {
		lines = append(lines, "All is in place.")
	}
	if len(lines) == 0 {
		return nil
	}
	_, err := fmt.Fprintln(stdout, strings.Join(lines, "\n"))
	return err
}
