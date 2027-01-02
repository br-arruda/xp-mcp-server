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
	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// openToWrite is for a command that writes, which is when the person is asked about the git that xp uses.
func openToWrite() (core.Workspace, error) {
	if err := core.RefuseRecordsOfBefore(); err != nil {
		return core.Workspace{}, err
	}
	if err := settle("git"); err != nil {
		return core.Workspace{}, err
	}
	return openWorkspace()
}

// settle asks about a program before it is used. Where nobody can answer, what there is to say comes from its
// use: the notice of another one, or the refusal.
func settle(name string) error {
	found, err := core.FindProgram(name)
	if err != nil || !canAsk() {
		return err
	}
	here := map[string]string{"": found.Found}
	var question string
	switch found.State {
	case program.Another:
		question = fmt.Sprintf("The PATH finds %s at %s, and xp uses %s, which you confirmed.\n"+
			"Use the other from now on? [y/N, or another path] ", name, found.Where(), found.Kept)
		here = map[string]string{"y": found.Found, "yes": found.Found, "": found.Kept, "n": found.Kept, "no": found.Kept}
	case program.Gone:
		question = fmt.Sprintf("%s was confirmed at %s, which is gone or cannot be executed. Enter confirms the one that the PATH finds, "+
			"or give another path.\n%s", name, found.Kept, pathQuestion(found))
	case program.Waiting:
		question = "Enter confirms the path that was found, or give another.\n" + pathQuestion(found)
	default:
		return nil
	}
	path, err := ask(name, question, here)
	if err != nil {
		return err
	}
	return core.ConfirmPrograms(map[string]string{name: path})
}

// pathQuestion is what is asked about a program that Enter confirms.
func pathQuestion(found program.Finding) string {
	shown := found.Found
	if shown == "" {
		shown = "not found; Enter goes on without it"
	}
	return fmt.Sprintf("%s%s [%s]: ", foundThrough(found), found.Name, shown)
}

// foundThrough is a line of its own, because the path is shown where the answer goes, and is empty when the entry of the
// PATH is a whole path.
func foundThrough(found program.Finding) string {
	if found.Through == "" {
		return ""
	}
	return found.Name + " was found " + found.Through + ".\n"
}

// setUp has the programs confirmed before the first project of a host.
func setUp(request core.NewProject) error {
	workingDir, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := core.RefuseNewProject(workingDir, givenOrganization, request); err != nil {
		return err
	}
	found, err := core.UnconfirmedPrograms()
	if err != nil || len(found) == 0 {
		return err
	}
	if !canAsk() {
		return fmt.Errorf("%s; with the yes of the person, confirm them with: %s; and try again", core.SayFound(found, "so nothing was created"), howToConfirm(found...))
	}
	_, _, err = askToConfirm(found, false)
	return err
}

// confirmOrLeave has the programs confirmed that no one confirmed on this host yet, and answers the ones that are left
// for later, with what to say of them.
func confirmOrLeave() (left []program.Finding, says string, err error) {
	found, err := core.ProgramsToConfirm()
	if err != nil || len(found) == 0 {
		return nil, "", err
	}
	why, wanted := "because there is no terminal to ask at", slices.Clone(found)
	if canAsk() {
		given, isLeft, err := askToConfirm(found, true)
		if err != nil || !isLeft {
			return nil, "", err
		}
		why = "because they were left for later"
		for n, one := range wanted {
			if path, answered := given[one.Name]; answered {
				wanted[n].Found = path
			}
		}
	}
	return found, core.SayFound(found, why) + ". To confirm them, only with the yes of the person: " + howToConfirm(wanted...), nil
}

// later is no path that ask answers, because those are whole.
const later = "later"

// askToConfirm keeps the answers only when none was to leave them for later: the first project of a host asks only
// where git was not confirmed, so git alone would leave the others never asked about.
func askToConfirm(found []program.Finding, mayLeave bool) (given map[string]string, isLeft bool, err error) {
	about := "xp calls these programs. Enter confirms the path that was found, or give another."
	if mayLeave {
		about += "\nAnswer " + later + " to confirm none of them now."
	}
	if _, err := fmt.Fprintln(errorOutput, about); err != nil {
		return nil, false, err
	}
	given = map[string]string{}
	for _, one := range found {
		meanings := map[string]string{"": one.Found}
		if mayLeave {
			meanings[later] = later
		}
		path, err := ask(one.Name, pathQuestion(one), meanings)
		if err != nil || path == later {
			return given, err == nil, err
		}
		if path != "" {
			given[one.Name] = path
		}
	}
	return given, false, core.ConfirmPrograms(given)
}

// howToConfirm is the command for the programs that the PATH finds.
func howToConfirm(found ...program.Finding) string {
	command := "xp edit settings"
	for _, one := range found {
		if one.Found != "" {
			command += " " + program.Flag(one.Name, one.Found)
		}
	}
	return command
}

// ask takes one of the answers that have a meaning, or a path that can be executed.
func ask(name, question string, meanings map[string]string) (string, error) {
	return askUntil(question, func(answer string) (string, error) {
		if path, known := meanings[strings.ToLower(answer)]; known {
			return path, nil
		}
		return program.Full(name, answer)
	})
}

func askYesOrNo(question string) (bool, error) {
	return askUntil(question, func(answer string) (bool, error) {
		switch strings.ToLower(answer) {
		case "y", "yes":
			return true, nil
		case "", "n", "no":
			return false, nil
		}
		return false, errors.New("answer y or n")
	})
}

// askUntil repeats the question until the answer is taken.
func askUntil[T any](question string, take func(answer string) (T, error)) (T, error) {
	var nothing T
	for {
		if _, err := fmt.Fprint(errorOutput, question); err != nil {
			return nothing, err
		}
		answer, err := readLine(os.Stdin)
		if err != nil {
			return nothing, errors.Join(errors.New("the question was not answered, so nothing was done"), err)
		}
		taken, err := take(answer)
		if err == nil {
			return taken, nil
		}
		if _, err := fmt.Fprintln(errorOutput, err); err != nil {
			return nothing, err
		}
	}
}

// readLine reads no byte after the line, which may be the text that the command takes.
func readLine(in io.Reader) (string, error) {
	var line []byte
	one := make([]byte, 1)
	for {
		if _, err := io.ReadFull(in, one); err != nil {
			return "", err
		}
		if one[0] == '\n' {
			return strings.TrimSpace(string(line)), nil
		}
		line = append(line, one[0])
	}
}

func canAsk() bool { return isDeviceOfAPerson(os.Stdin) && isDeviceOfAPerson(os.Stderr) }

// programsFlag takes the flag once for each program.
func programsFlag(flags *flag.FlagSet) map[string]string {
	given := map[string]string{}
	flags.Func("program", "confirm the path of a program that xp calls on this host, as `name=path`: "+strings.Join(program.Names(), ", ")+
		"; it may be repeated, and is given alone", func(value string) error {
		name, path, found := strings.Cut(value, "=")
		if !found {
			return errors.New("use <name>=<path>")
		}
		given[name] = path
		return nil
	})
	return given
}

func confirmPrograms(given map[string]string, output outputFormat, stdout io.Writer) error {
	if err := core.ConfirmPrograms(given); err != nil {
		return err
	}
	programs, err := core.ReadPrograms()
	if err != nil {
		return err
	}
	record := struct {
		Programs []core.Program `json:"programs"`
	}{programs}
	return writeRecord(stdout, output, record, inMarkdown(stdout, func(w io.Writer) error {
		out := printer{w: w}
		writePrograms(&out, programs)
		return out.err
	}))
}

func writePrograms(out *printer, programs []core.Program) {
	var problems []string
	var rows [][]string
	for _, one := range programs {
		confirmed, path := "no", one.Path
		if one.Confirmed {
			confirmed = "yes"
		}
		if path == "" {
			path = "not found"
		}
		rows = append(rows, []string{one.Name, confirmed, path})
		if one.Path != "" && one.Problem != "" {
			problems = append(problems, one.Problem)
		}
	}
	out.table([]string{"PROGRAM", "CONFIRMED", "PATH"}, rows)
	for _, problem := range problems {
		out.printf("\n%s\n", inline(problem))
	}
}
