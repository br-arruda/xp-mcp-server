package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

const usage = `usage: %[1]s <verb> [type] [flags] <number>

The verb comes first, then the type of record. For a story, a spike or a bug the type may be left out,
because one number names one story, spike or bug in the whole project: 66, or S066 as its file is named.
The project of a command is the one of -p or --project, or else the one of the variable XP_PROJECT, the default of the folder, that use
and create project set, or the only one that has the repository, by its settings or its items.
The records of each organization are apart. The one of a command is the one of -o or --organization, or else the one of the variable
XP_ORGANIZATION, the one of the default of the folder, the one that the origin of the repository names, as acme of acme/shop,
the default-organization of config.toml, or the only one whose records this machine has.
The label of a project cannot be a word of the command line: a verb, a type, a status or a word of the settings.
A flag is given only once, except --acceptance-criteria, --uncertainties, --tag and --program.
What a command reads is printed as markdown. A terminal shows it with style; with NO_COLOR set, in a pipe or in a file
it is the markdown itself. XP_STYLE=dark, light or none gives the background for the colors of a code.
With --output json or yaml it is for a program, and so are the backlog and the lists of
projects, iterations and items, and a search, with csv or tsv.

  mcp                                    start the MCP server over standard input and output
  backlog                                print what is open in the project: its iterations and, after them, the items that are in none
  check                                  list what is to correct by hand in the records of the project, open and closed, with exit status 1 when there is something, and what to think about in its priorities and dependencies
  check decisions                        check the form of the files of decisions (ADRs) given, by the table of the decision of the project that says it, with exit status 1 when one departs from it
  list projects                          list the projects of the organization
  list iterations                        list the iterations of the project, open and closed
  list items|stories|spikes|bugs         list the stories, spikes and bugs of the project, by iteration, in the order in which they are to be done, or only the sections of each that --only names, in the order in which they were done
  list criteria                          list the acceptance criteria not met of the open stories and bugs, by iteration, and in each first those that hold back the most open items
  list documents                         list the documents of the project that govern the code, which are its document, its decisions and its contract, with their titles and paths, and from which folder and branch they were read
  search                                 list the open stories, spikes and bugs that have all the words given, in the title, the tags, the origin, the code, the reason of a block or of a discard or the text, whatever the case and the accents, with the line where one was found
  show [story|spike|bug]                 print a story, a spike or a bug whole, or only the sections that --only names
  show iteration                         print an iteration whole, with all its stories, spikes and bugs and what can go in parallel, or only the sections that --only names
  show document                          print one of those documents whole, by its name, or a decision by its number
  show settings                          print where the records and each artifact of the project live, the language of the records, whether the work uses worktrees, whether the records are public, when the texts for others cite an item, their sections, the programs that xp calls and the editor that it opens
  create project                         create a project among the records of its organization, with its documents in this repository or among the records too
  create iteration                       create an open iteration in the project
  create story                           create a pending story in an iteration or, with only its title, in the backlog, asking for each field at a terminal when nothing is given, or with --interactive
  create spike                           create a pending spike in an iteration or, with only its title, in the backlog, asking for each field at a terminal when nothing is given, or with --interactive
  create bug                             create a pending bug in an iteration, where it comes before every story and spike that is not insane, or, with only its title, in the backlog, asking in the same way
  edit [story|spike|bug]                 change the title or the fields of a story, a spike or a bug, with flags or in your editor
  edit text [story|spike|bug|iteration]  replace the text of a story, a spike, a bug or an iteration in your editor, or write it from a file
  edit iteration                         open in your editor a folder with an iteration, and all its stories, spikes and bugs, and write what was saved in one commit; or change its title
  edit project                           open in your editor the folder of the project, with all its iterations and its backlog; another iteration in the field of an item moves it
  edit settings                          change where one artifact of the project lives, moving no file, the language of the records, whether the work uses worktrees, whether the records are public, when the texts for others cite an item, or a heading; or confirm the programs that xp calls
  move [story|spike|bug]                 move pending stories, spikes or bugs, one or many in one commit, to another open iteration, or to the backlog; when one cannot move, none does
  status [story|spike|bug]               change the status of a story, a spike or a bug
  close iteration                        close an iteration whose stories, spikes and bugs are all done or discarded
  delete [story|spike|bug]               take a story, a spike or a bug out of sight, removing nothing
  recover [story|spike|bug]              bring a deleted story, spike or bug back with the status it had
  sync                                   send and bring the records of the organization now; with a conflict, open a merge, and conclude it when it is run again
  use                                    say which project the commands in this folder are of, and why; with the label of one, make it the default of the folder, on this machine
  setup                                  install or update the skill this build carries, which tells the assistant how to use the server, and its agents; ask about the programs that xp calls and that were not confirmed on this machine; clone the records of the organization from their remote, or create them, and complete them with what keeps secrets out and the markdown in order, and ask about its hooks on this machine; --only skill or --only hooks does one part

Run "%[1]s <verb> [type] --help" to see the flags and arguments of a command.
Run "%[1]s --version" to see which build of %[1]s this is.`

type misuse struct{ reason string }

func (m misuse) Error() string { return m.reason }

// invalidValue is of a flag that is in its place, so its message says all there is to correct and the
// usage does not follow it.
type invalidValue struct{ reason string }

func (v invalidValue) Error() string { return v.reason }

type help struct {
	flags     *flag.FlagSet
	types     string
	arguments []string
	note      string
}

func (help) Error() string { return "help requested" }

var helpFlags = []string{"-h", "-help", "--help"}

type subcommand func(args []string, stdout io.Writer) error

var subcommands = map[string]subcommand{
	"mcp":     serveMCP,
	"backlog": printBacklog,
	"check":   checkRecords,
	"list":    list,
	"search":  search,
	"show":    showItem,
	"create":  create,
	"edit":    editItem,
	"move":    moveItem,
	"status":  changeStatus,
	"close":   closeRecord,
	"delete":  deleteItem,
	"recover": recoverItem,
	"sync":    syncRecords,
	"setup":   setUpTheMachine,
	"use":     useProject,
}

func main() {
	os.Exit(run(system.ProgramName(os.Args[0]), os.Args[1:], shownToAPerson(os.Stdout), errorOutput))
}

func run(name string, args []string, stdout, stderr io.Writer) int {
	startedAs, doing = name, strings.Join(append([]string{name}, args[:min(1, len(args))]...), " ")
	opened, givenOrganization, noticesAreTold, answerIsLost, toCorrect = core.Workspace{}, "", false, false, nil
	program.Use(program.Choice{})
	core.SetRelease(version)
	status := runCommand(name, args, stdout, stderr)
	if updatesTheSkills(args) {
		answerIsLost = updateTheSkills(name, stderr) != nil || answerIsLost
	}
	if !noticesAreTold {
		answerIsLost = tellNotices(name, stderr) != nil || answerIsLost
	}
	if !answerIsLost {
		// What could not be forgotten is told again by the next command.
		_ = opened.Told()
	}
	return status
}

// They go apart from what was asked for, which may be the text of a file or the input of a program.
func tellNotices(name string, stderr io.Writer) error {
	var failed []error
	for _, problem := range toCorrect {
		_, err := fmt.Fprintf(stderr, "%s: To correct by hand: %s\n", name, visibleInALine(problem))
		failed = append(failed, err)
	}
	for _, one := range opened.AlreadyStarted() {
		_, err := fmt.Fprintf(stderr, "%s: Warning: %s\n", name, one.Notice)
		failed = append(failed, err)
	}
	if remote := opened.Remote(); remote != nil {
		for _, sentence := range remote.Sentences(commitFor(stderr)) {
			_, err := fmt.Fprintf(stderr, "%s: %s\n", name, sentence)
			failed = append(failed, err)
		}
	}
	for _, notice := range slices.Concat(opened.ReadingNotices(), program.Notices(), opened.SetupNotices(), opened.ModelNotices()) {
		_, err := fmt.Fprintf(stderr, "%s: %s\n", name, notice)
		failed = append(failed, err)
	}
	return errors.Join(failed...)
}

func runCommand(name string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return printUsage(name, stderr)
	}
	if slices.Contains(helpFlags, args[0]) {
		return printHelp(name, stdout)
	}
	command := subcommands[args[0]]
	if args[0] == versionFlag {
		command = printVersion(name)
	}
	if command == nil {
		_, _ = fmt.Fprintf(stderr, "%s: unknown command %q\n", name, args[0])
		return printUsage(name, stderr)
	}
	err := command(args[1:], stdout)
	if errors.Is(err, flag.ErrHelp) {
		return printHelp(name, stdout)
	}
	var asked help
	if errors.As(err, &asked) {
		return printCommandHelp(name, asked, stdout)
	}
	if errors.Is(err, errStartLost) || errors.Is(err, errMergeOpen) || errors.Is(err, errToCorrect) {
		return 1
	}
	var wrongUse misuse
	if errors.As(err, &wrongUse) {
		_, _ = fmt.Fprintf(stderr, "%s %s: %s\n", name, args[0], wrongUse.reason)
		return printUsage(name, stderr)
	}
	var wrongValue invalidValue
	if errors.As(err, &wrongValue) {
		_, _ = fmt.Fprintf(stderr, "%s %s: %s\n", name, args[0], wrongValue.reason)
		return 2
	}
	if err != nil {
		text := err.Error()
		var refused core.ArgumentError
		if errors.As(err, &refused) {
			text = strings.Replace(text, refused.Error(), refused.Before+"--"+strings.ReplaceAll(refused.Argument, "_", "-")+refused.After, 1)
		}
		_, _ = fmt.Fprintf(stderr, "%s %s: %s\n", name, args[0], text)
		if errors.Is(err, errGaveUp) {
			return statusGivenUp
		}
		return 1
	}
	return 0
}

// statusGivenUp is the one of a program that the person stopped with Ctrl+C.
const statusGivenUp = 130

func printUsage(name string, stderr io.Writer) int {
	_, _ = fmt.Fprintf(stderr, usage+"\n", name)
	return 2
}

func printHelp(name string, stdout io.Writer) int {
	if _, err := fmt.Fprintf(stdout, usage+"\n", name); err != nil {
		return 1
	}
	return 0
}

func printCommandHelp(name string, asked help, stdout io.Writer) int {
	line := []string{"usage:", name, asked.flags.Name()}
	if asked.types != "" {
		line = append(line, asked.types)
	}
	hasFlags := false
	asked.flags.VisitAll(func(*flag.Flag) { hasFlags = true })
	if hasFlags {
		line = append(line, "[flags]")
	}
	line = append(line, asked.arguments...)
	asked.flags.SetOutput(stdout)
	if _, err := fmt.Fprintln(stdout, strings.Join(line, " ")); err != nil {
		return 1
	}
	if asked.note != "" {
		if _, err := fmt.Fprintln(stdout, asked.note); err != nil {
			return 1
		}
	}
	asked.flags.PrintDefaults()
	return 0
}

func serveMCP(args []string, _ io.Writer) error {
	if err := parse(flag.NewFlagSet("mcp", flag.ContinueOnError), args); err != nil {
		return err
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return err
	}
	if started, err := startedFrom(); err == nil {
		program.WatchSelf(started, buildDescription())
	}
	program.NoticeAlso(skillNotices)
	serves := server.New(workingDir, buildDescription())
	return serves.Run(context.Background(), serves.Over(os.Stdin, os.Stdout))
}

// startedFrom answers the path that the server was started by, with its links kept: an update may point a link to
// a new folder and leave the old binary in place, which the resolved path, the one os.Executable gives, would miss.
// That path is taken only when it is this same binary: a shim, or a lookup of Windows that the PATH does not repeat,
// would have the server watch a file that no release replaces.
func startedFrom() (string, error) {
	called, err := calledFrom()
	running, failed := os.Executable()
	if failed != nil || (err == nil && isSameFile(called, running)) {
		return called, err
	}
	return running, nil
}

// calledFrom answers the file that the PATH finds by the name that this program was called by, which may be a shim
// that runs it.
func calledFrom() (string, error) {
	given, err := exec.LookPath(os.Args[0])
	if err != nil {
		return os.Executable()
	}
	return filepath.Abs(given)
}

func printBacklog(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("backlog", flag.ContinueOnError)
	from := sourceFlags(flags)
	output := outputFlagOfAList(flags)
	var order sortOrder
	sortFlag(flags, &order, "in one table of all the open iterations and the backlog, in place of the order in which it is to be done; JSON and YAML stay by iteration and state, and are sorted inside each")
	var only typeFilter
	flags.Var(&only, "type", "only the ones of this `type`: story, spike or bug, or its letter in the column TYPE, S, K or B; in JSON and YAML, next is of the whole project")
	var tags tagFilter
	tagFlag(flags, &tags)
	if err := errors.Join(parse(flags, args), from.check(), from.checkSort(order)); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read := func(label string) (core.Backlog, error) {
		backlog, err := workspace.ReadBacklog(label)
		only.apply(&backlog)
		tags.apply(&backlog)
		backlog.UnplannedItems = len(backlog.Unplanned)
		order.sort(backlog.Unplanned)
		for _, iteration := range backlog.Iterations {
			for _, state := range iteration.Groups() {
				order.sort(*state)
			}
		}
		return backlog, err
	}
	if *from.every {
		every, err := readEvery(workspace, read)
		if err != nil {
			return err
		}
		var problems []string
		for _, backlog := range every.Projects {
			problems = append(problems, backlog.Problems...)
		}
		return writeList(stdout, *output, every, sheetOfEveryBacklog(every.Projects, order), problems, inMarkdown(stdout, func(w io.Writer) error { return writeEveryBacklog(w, every.Projects, order, only, tags) }))
	}
	backlog, err := read(*from.project)
	if err != nil {
		return err
	}
	return writeList(stdout, *output, backlog, sheetOfBacklog(backlog, order), backlog.Problems, inMarkdown(stdout, func(w io.Writer) error { return writeBacklog(w, backlog, order, only, tags) }))
}

func showItem(args []string, stdout io.Writer) error {
	if rest, named := withoutType(args, iterationType, func(flags *flag.FlagSet) { showFlags(flags) }); named {
		return showIteration(rest, stdout)
	}
	if _, named := withoutType(args, textType, func(flags *flag.FlagSet) { showFlags(flags) }); named {
		return invalidValue{`there is no "show text": "xp show [story|spike|bug|iteration] <number>" prints all the text, and --only the sections that it names`}
	}
	if rest, named := withoutType(args, documentType, func(flags *flag.FlagSet) { settingsFlags(flags) }); named {
		return showDocument(rest, stdout)
	}
	if rest, named := withoutType(args, settingsType, func(flags *flag.FlagSet) { settingsFlags(flags) }); named {
		return showSettings(rest, stdout)
	}
	flags := flag.NewFlagSet("show", flag.ContinueOnError)
	project, output, only, deleted := showFlags(flags)
	itemType, positional, err := parseItem(flags, args, numberArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = `An iteration is shown with "xp show iteration <number>", ` +
			`and where the records and each artifact of the project live, the language of the records and their sections with "xp show settings"; a document of the project with "xp show document <name>".`
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read := workspace.ReadItem
	if *deleted {
		read = workspace.ReadDeletedItem
	}
	item, err := read(core.ItemName{Project: *project, Number: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	if *only != "" {
		return shown{item.Type, item.Number, item.Title, item.NeedsRefinement, item.Version, item.Problems, item.Sections, item.IsUnreadable}.write(stdout, *output, *only)
	}
	record := struct {
		core.Item
		OtherSections []core.Section `json:"other_sections,omitempty"`
	}{item, withoutField(item.Sections)}
	return writeRecord(stdout, *output, record, inMarkdown(stdout, func(w io.Writer) error { return writeItem(w, item) }))
}

func showFlags(flags *flag.FlagSet) (project *string, output *outputFormat, only *string, deleted *bool) {
	return projectFlag(flags), outputFlag(flags), onlyFlag(flags), flags.Bool("deleted", false, "print a deleted story, spike or bug")
}

var textTypeWords = append(slices.Clone(itemTypeWords), iterationType)

const (
	iterationType = "iteration"
	projectType   = "project"
	textType      = "text"
	settingsType  = "settings"
)

// The words "iteration", "project", "text", "document" and "settings" are the type of what is shown or edited,
// so like any type they may come before or after the flags.
func withoutType(args []string, word string, define func(*flag.FlagSet)) (rest []string, named bool) {
	flags := flag.NewFlagSet(word, flag.ContinueOnError)
	define(flags)
	if len(args) > 0 && args[0] == word {
		return args[1:], true
	}
	// What is wrong in the flags is told by the command that takes them, so here it is not.
	flags.SetOutput(io.Discard)
	if flags.Parse(args) != nil || flags.Arg(0) != word {
		return nil, false
	}
	return slices.Concat(args[:len(args)-flags.NArg()], flags.Args()[1:]), true
}

func moveItem(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("move", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	iteration := flags.String("iteration", "", "number of the open iteration it goes to, or backlog, for it to be in none; needed")
	itemType, numbers, err := parseItem(flags, args, numberArgument+andMore)
	if err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	moved, err := workspace.MoveItems(core.ItemMove{Project: *project, Type: itemType, Numbers: numbers, Iteration: *iteration})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, moved, func() error {
		out := printer{w: stdout}
		for _, item := range moved.Moved {
			out.printf("%s %d is now in %s.\n", capitalized(item.Type), item.Number, records.PlaceInWords(moved.Iteration))
		}
		for _, item := range moved.AlreadyThere {
			out.printf("%s %d was already in %s.\n", capitalized(item.Type), item.Number, records.PlaceInWords(moved.Iteration))
		}
		return out.err
	})
}

func changeStatus(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	reason := flags.String("reason", "", "why the item is discarded; needed to discard it")
	findings := flags.String("findings", "", "what the spike found out, one markdown text; needed to conclude a spike, and to conclude a bug that does not have them: the path followed, with what was ruled out and how, and the root cause under a heading of level 3, \"### Root cause\" unless the settings give it another name")
	decisions := flags.String("decisions", "", `the decisions taken on the way, each with its reason, or "none", and a commit named by its link; needed for done, and only when the item does not have them`)
	result := flags.String("result", "", "what came out, in a few lines, and a commit named by its link; needed for done, and only when the item does not have it")
	code := flags.String("code", "", codeUsage+"; only to conclude a spike")
	by := flags.String("by", "", "who makes the change")
	agent := flags.String("agent", "", "the agent that gets the item; only for in_progress, and shown while the item is so")
	worktree := flags.String("worktree", "", "the worktree where the work is done: its name, or its path relative to the main checkout; only for in_progress")
	branch := flags.String("branch", "", "the branch where the work is done; only for in_progress")
	takeOver := flags.Bool("take-over", false, "start also what is already in progress, after you agreed with who has it")
	itemType, positional, err := parseItem(flags, args, numberArgument, "<status>")
	if err != nil {
		return err
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	if positional[1] == inProgress {
		workspace.BringNow()
	}
	read, err := workspace.ReadItem(core.ItemName{Project: *project, Number: positional[0], Type: itemType})
	if err != nil {
		return err
	}
	item, err := changeItemStatus(workspace, read, core.StatusChange{
		Project: *project, Number: positional[0], Status: positional[1], Reason: *reason, Findings: *findings,
		Decisions: *decisions, Result: *result, Code: *code, By: *by, TakeOver: *takeOver, IsWhereTheWorkIs: true,
		Holder: records.Holder{Agent: *agent, Worktree: *worktree, Branch: *branch},
	})
	if err != nil {
		return err
	}
	if positional[1] == inProgress && workspace.LostStart(item) {
		return errors.Join(writeRecord(stdout, *output, item, nil), errStartLost)
	}
	more := ""
	if *code != "" {
		more = "Its code: " + placeOf(*item.Code) + "\n"
	}
	if item.TakenFrom != "" {
		more = "It was taken over from who had it " + item.TakenFrom + ".\n"
	}
	if item.Warning != "" {
		more += "Warning: " + item.Warning + "\n"
	}
	if item.ToResume != "" {
		more += item.ToResume + ".\n"
	}
	return writeRecord(stdout, *output, item, printf(stdout, "%s %d of %s is now %s.\n%s",
		capitalized(item.Type), item.Number, records.PlaceInWords(item.Iteration), item.Status, more))
}

// errStartLost makes the command fail with nothing more to print: who has the item is among the notices.
var errStartLost = errors.New("another host had already started the item")

func changeItemStatus(workspace core.Workspace, read core.Item, change core.StatusChange) (core.Item, error) {
	change.Version = read.Version
	item, err := workspace.ChangeItemStatus(change)
	return item, shownIfStale(workspace, read, change.Project, err)
}

func closeRecord(args []string, stdout io.Writer) error {
	if len(args) > 0 && slices.Contains(helpFlags, args[0]) {
		return flag.ErrHelp
	}
	flags := flag.NewFlagSet("close iteration", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	reason := flags.String("reason", "", "what was not delivered and why; needed when an item of it was discarded")
	recordType, positional, err := typed(flags, args, []string{iterationType}, []string{numberArgument})
	if err != nil {
		return err
	}
	if recordType == "" {
		return misuse{`name the type of what to close, as in "close iteration <number>"`}
	}
	if err := checkCount(positional, []string{numberArgument}); err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	iteration, err := workspace.CloseIteration(core.IterationClosing{Project: *project, Number: positional[0], Reason: *reason})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, iteration,
		printf(stdout, "Iteration %d is now closed, %s.\n", iteration.Number, iteration.Ending))
}

const (
	numberArgument = "<number>"
	// After the last argument, it may be given many times.
	andMore = "..."
)

const (
	shortOfProject      = "p"
	organizationFlag    = "organization"
	shortOfOrganization = "o"
)

var longOf = map[string]string{shortOfProject: projectType, shortOfOrganization: organizationFlag}

var givenOrganization string

func ofOrganization(flags *flag.FlagSet) {
	keep := func(name string) error {
		givenOrganization = name
		if name == "" {
			return errors.New("the name of the organization is empty")
		}
		return nil
	}
	flags.Func(organizationFlag, "`name` of the organization whose records are used, as acme of acme/shop; without it, the one of the variable XP_ORGANIZATION, then the one of the default of the folder, the one that the origin of the repository names, the default-organization of config.toml, and then the only one whose records this machine has", keep)
	flags.Func(shortOfOrganization, "the same as --organization", keep)
}

func projectFlag(flags *flag.FlagSet) *string {
	ofOrganization(flags)
	project := flags.String("project", "", "label of the project; without it, the one of the variable XP_PROJECT, then the default of the folder, that xp use and xp create project set, and then the only one that has the repository")
	flags.StringVar(project, shortOfProject, "", "the same as --project")
	return project
}

func parse(flags *flag.FlagSet, args []string, arguments ...string) error {
	if err := parseFlags(flags, args, arguments); err != nil {
		return err
	}
	if len(arguments) == 0 && flags.NArg() > 0 {
		return misuse{"unexpected argument " + flags.Arg(0)}
	}
	return checkCount(flags.Args(), arguments)
}

func parseFlags(flags *flag.FlagSet, args []string, arguments []string) error {
	flags.SetOutput(io.Discard)
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return help{flags: flags, arguments: arguments}
	}
	if err != nil && err.Error() == "flag provided but not defined: -"+everyFlag {
		return invalidValue{"-" + everyFlag + " shows every project, and only backlog, search and the lists of iterations, items, stories, spikes, bugs, criteria and documents take it; xp list projects has them all"}
	}
	// The package flag tells one error from another only by the text.
	if err != nil && strings.HasPrefix(err.Error(), "invalid ") {
		return invalidValue{err.Error()}
	}
	if err != nil {
		return misuse{err.Error()}
	}
	if name := givenTwice(flags, args); name != "" {
		return invalidValue{"--" + name + " is given more than once; give it only once"}
	}
	return nil
}

var repeatableFlags = []string{"acceptance-criteria", "uncertainties", "tag", "program"}

// givenTwice reads again what was already accepted, because the package flag keeps only the last value.
func givenTwice(flags *flag.FlagSet, args []string) (name string) {
	seen := map[string]bool{}
	again := flag.NewFlagSet("", flag.ContinueOnError)
	again.SetOutput(io.Discard)
	flags.VisitAll(func(each *flag.Flag) {
		given := cmp.Or(longOf[each.Name], each.Name)
		note := func(string) error {
			if seen[given] && !slices.Contains(repeatableFlags, given) {
				name = given
				return errors.New("given twice")
			}
			seen[given] = true
			return nil
		}
		if yesOrNo, ok := each.Value.(interface{ IsBoolFlag() bool }); ok && yesOrNo.IsBoolFlag() {
			again.BoolFunc(each.Name, "", note)
			return
		}
		again.Func(each.Name, "", note)
	})
	_ = again.Parse(args)
	return name
}

func checkCount(positional, arguments []string) error {
	mayHaveMore := len(arguments) > 0 && strings.HasSuffix(arguments[len(arguments)-1], andMore)
	if len(positional) < len(arguments) || len(positional) > len(arguments) && !mayHaveMore {
		return misuse{"needs " + strings.Join(arguments, " ")}
	}
	for _, given := range positional[len(arguments):] {
		if strings.HasPrefix(given, "-") {
			return invalidValue{fmt.Sprintf("%q comes after a number; give the flags first", given)}
		}
	}
	return nil
}

var itemTypeWords = []string{"story", "spike", "bug"}

func parseItem(flags *flag.FlagSet, args []string, arguments ...string) (itemType string, positional []string, err error) {
	return parseTyped(flags, args, itemTypeWords, arguments...)
}

func parseTyped(flags *flag.FlagSet, args, typeWords []string, arguments ...string) (recordType string, positional []string, err error) {
	recordType, positional, err = typed(flags, args, typeWords, arguments)
	var asked help
	if errors.As(err, &asked) {
		asked.types = "[" + strings.Join(typeWords, "|") + "]"
		return "", nil, asked
	}
	if err != nil {
		return "", nil, err
	}
	return recordType, positional, checkCount(positional, arguments)
}

// The type word comes first or after the flags, right before the arguments.
func typed(flags *flag.FlagSet, args, typeWords, arguments []string) (recordType string, positional []string, err error) {
	if len(args) > 0 && slices.Contains(typeWords, args[0]) {
		err := parseFlags(flags, args[1:], arguments)
		return args[0], flags.Args(), err
	}
	if err := parseFlags(flags, args, arguments); err != nil {
		return "", nil, err
	}
	positional = flags.Args()
	if len(positional) > 0 && slices.Contains(typeWords, positional[0]) {
		return positional[0], positional[1:], nil
	}
	if len(positional) > 0 && slices.Contains(core.ReservedLabels(), positional[0]) {
		return "", nil, misuse{fmt.Sprintf("%q is a word of the command line, not a number", positional[0])}
	}
	return "", positional, nil
}

var (
	startedAs string
	// The command that who waits for its write is told of, without what it was given, which may be a text of the person.
	doing string
)

// What the command has to say besides its answer is told by run after it, also when the command failed.
var (
	opened         core.Workspace
	noticesAreTold bool
	answerIsLost   bool
	toCorrect      []string
)

func openWorkspace() (core.Workspace, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return core.Workspace{}, err
	}
	opened, err = core.OpenWorkspace(workingDir, givenOrganization)
	opened = opened.Doing(doing)
	return opened, err
}

// openToChange is for a command that reads only to make its own write.
func openToChange() (core.Workspace, error) {
	workspace, err := openToWrite()
	return workspace.AsItIsHere(), err
}
