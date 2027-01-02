package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

var creations = map[string]subcommand{
	"project":   createProject,
	"iteration": createIteration,
	"story":     createStory,
	"spike":     createSpike,
	"bug":       createBug,
}

var create = byType(creations, "project, iteration, story, spike or bug")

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

func createProject(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create project", flag.ContinueOnError)
	separate := flags.Bool("separate", false, "create it also beside the records of a repository of the same name under another host, which is not this one")
	withNone := flags.Bool("no-repository", false, "have its documents among the records, and in no repository of code, with no question")
	ofOrganization(flags)
	output := outputFlag(flags)
	err := parse(flags, args, "<label>")
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Its documents live in the repository of this checkout, and it becomes the default of this folder, as with xp use; in a checkout of another organization nothing is created without --no-repository. " +
			"A git repository is enough, with or without a remote; the organization is the one of --organization, or else the one of the variable XP_ORGANIZATION, the default of the folder, the origin, the default-organization of config.toml, or the only one whose records this machine has. " +
			"With --no-repository the documents live among the records. Outside any git repository there is no other place, and xp asks whether that is so, unless --no-repository, or create-without-repository = true in config.toml, says yes. " +
			"A label cannot be a word of the command line; the refusal lists them."
		return asked
	}
	if err != nil {
		return err
	}
	request := core.NewProject{Label: flags.Arg(0), Separate: *separate, NoRepository: *withNone}
	if err := confirmNoRepository(&request, func() error { return setUp(request) }); err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	var project core.Project
	// Without a git that could be used yet, setUp did not know where the project would be.
	if err := confirmNoRepository(&request, func() error { project, err = workspace.CreateProject(request); return err }); err != nil {
		return err
	}
	of := ""
	if organization := workspace.OrganizationToTell(); organization != "" {
		of = fmt.Sprintf(" of the organization %q", organization)
	}
	return writeRecord(stdout, *output, project, printf(stdout, "Project %q%s created; it is now the default of %s.\n", project.Label, of, project.DefaultOf))
}

// confirmNoRepository asks the person when that is what act waits for, and acts again with their yes.
func confirmNoRepository(request *core.NewProject, act func() error) error {
	refused := act()
	waits, is := errors.AsType[core.NotConfirmed](refused)
	if !is || !canAsk() {
		return refused
	}
	accepted, err := askYesOrNo(fmt.Sprintf("%s is not inside a git repository, so the documents of project %q, which are the vision, the decisions and the contract, will live among the records, and not in a repository of code.\nCreate it so? [y/N] ", waits.Folder, request.Label))
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("nothing was created; to have the documents in a repository, with or without a remote, run git init there first")
	}
	request.NoRepository = true
	return act()
}

func createIteration(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create iteration", flag.ContinueOnError)
	output := outputFlag(flags)
	project := projectFlag(flags)
	if err := parse(flags, args, "<title>"); err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	iteration, err := workspace.CreateIteration(core.NewIteration{Project: *project, Title: flags.Arg(0)})
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, iteration, printf(stdout, "Iteration %d created.\n", iteration.Number))
}

func createStory(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create story", flag.ContinueOnError)
	fields := map[string]any{}
	storyFlags(flags, fields)
	return createItem(flags, args, fields, stdout, "story", core.Workspace.CreateStory)
}

func createSpike(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create spike", flag.ContinueOnError)
	fields := map[string]any{}
	spikeFlags(flags, fields)
	return createItem(flags, args, fields, stdout, "spike", core.Workspace.CreateSpike)
}

func createBug(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("create bug", flag.ContinueOnError)
	fields := map[string]any{}
	evidenceFlag(flags, fields)
	criteriaFlag(flags, fields)
	return createItem(flags, args, fields, stdout, "bug", core.Workspace.CreateBug)
}

func createItem(flags *flag.FlagSet, args []string, fields map[string]any, stdout io.Writer, itemType string,
	create func(core.Workspace, core.NewItem) (core.Item, error)) error {
	commonFlags(flags, fields)
	project := projectFlag(flags)
	iteration := flags.String("iteration", "", "number of the iteration it goes to; with none, or with backlog, it goes to the backlog, where only a title is needed")
	interactive := flags.Bool("interactive", false, "ask for each field at the terminal, with what was given already filled in; with no parameter at all it is asked too")
	output := outputFlag(flags)
	if err := parseFlags(flags, args, []string{titleArgument}); err != nil {
		return err
	}
	points, _ := fields["points"].(int)
	dependsOn, _ := fields["depends_on"].([]string)
	tags, _ := fields["tags"].([]string)
	needsRefinement, _ := fields["needs_refinement"].(bool)
	text := func(field string) string { given, _ := fields[field].(string); return given }
	request := core.NewItem{
		Project: *project, Iteration: *iteration, Title: flags.Arg(0), Points: points, TimeBox: text("time_box"),
		Priority: text("priority"), DependsOn: dependsOn, NeedsRefinement: needsRefinement, Tags: tags, Origin: text("origin"),
		AcceptanceCriteria: text("acceptance_criteria"), Evidence: text("evidence"), Uncertainties: text("uncertainties"),
	}
	asked, howToBeAsked := findPerson(), ""
	if asked != nil {
		howToBeAsked = "; with --interactive, xp asks for what is missing"
	}
	open := openToWrite
	switch {
	case flags.NArg() > 1:
		return checkCount(flags.Args(), []string{titleArgument})
	case *interactive && asked == nil:
		return nobodyToAsk(request.Missing(itemType))
	case *interactive || len(args) == 0 && asked != nil:
		open = openToChange
	case flags.NArg() == 0:
		return misuse{"needs " + titleArgument + howToBeAsked}
	default:
		asked = nil
	}
	workspace, err := open()
	if err != nil {
		return err
	}
	var item core.Item
	if asked != nil {
		item, err = asked.createAsked(workspace, itemType, request, func(confirmed core.NewItem) (core.Item, error) {
			return create(workspace, confirmed)
		})
	} else {
		item, err = create(workspace, request)
	}
	if _, isMissing := errors.AsType[core.MissingField](err); isMissing {
		return fmt.Errorf("%w%s", err, howToBeAsked)
	}
	if err != nil {
		return err
	}
	howToPlan := ""
	if item.Iteration == 0 {
		howToPlan = fmt.Sprintf(" To plan it: xp move --iteration <number> %d", item.Number)
	}
	return writeRecord(stdout, *output, item,
		printf(stdout, "%s %d created in %s.%s\n", capitalized(item.Type), item.Number, records.PlaceInWords(item.Iteration), howToPlan))
}

const titleArgument = "<title>"

func nobodyToAsk(missing []string) error {
	says := "--interactive asks at a terminal, and there is none here"
	if canAsk() {
		says = fmt.Sprintf("--interactive cannot draw at a terminal with TERM=%q", os.Getenv("TERM"))
	}
	if len(missing) == 0 {
		return invalidValue{says + "; leave it out, since nothing is missing"}
	}
	for n, name := range missing {
		missing[n] = "--" + strings.ReplaceAll(name, "_", "-")
		if name == "title" {
			missing[n] = titleArgument
		}
	}
	return invalidValue{says + "; leave it out, and give what is missing: " + strings.Join(missing, ", ")}
}

func storyFlags(flags *flag.FlagSet, fields map[string]any) {
	criteriaFlag(flags, fields)
	flags.Func("points", pointsUsage, func(value string) error { return setPoints(fields, value) })
}

const pointsUsage = "estimate of the story, one of " + core.StoryPointScale

func setPoints(fields map[string]any, value string) error {
	points, err := strconv.Atoi(value)
	if err != nil {
		return errors.New("use one of " + core.StoryPointScale)
	}
	fields["points"] = points
	return nil
}

func criteriaFlag(flags *flag.FlagSet, fields map[string]any) {
	listFlag(flags, fields, "acceptance-criteria", "acceptance_criteria", "the acceptance criteria, one markdown text")
}

func evidenceFlag(flags *flag.FlagSet, fields map[string]any) {
	textFlag(flags, fields, "evidence", "evidence", "the evidence of the bug, one markdown text: what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected")
}

func spikeFlags(flags *flag.FlagSet, fields map[string]any) {
	listFlag(flags, fields, "uncertainties", "uncertainties", "the uncertainties the spike answers, one markdown text")
	textFlag(flags, fields, "time-box", "time_box", `how long the spike may take, such as "2h" or "30min"`)
}

func commonFlags(flags *flag.FlagSet, fields map[string]any) {
	textFlag(flags, fields, "priority", "priority", "insane, high, normal, low or lowest; without it, normal")
	wordsFlag(flags, fields, "depends-on", "depends_on", `numbers of the stories, spikes and bugs that have to be done before it, such as "63,77"`)
	flags.BoolFunc("needs-refinement", "the item still has to be refined: until then it may have only a title, also in an iteration, and neither starts nor is done; --needs-refinement=false takes the mark away", func(value string) error {
		needsRefinement, err := strconv.ParseBool(value)
		if err != nil {
			return errors.New("give true or false")
		}
		fields["needs_refinement"] = needsRefinement
		return nil
	})
	flags.Func("tags", `all the tags of the item, words to find it by, between commas, such as "cli,docs"; xp writes them in lower case, each once`, func(value string) error {
		fields["tags"] = tagsIn(value)
		return nil
	})
	textFlag(flags, fields, "origin", "origin", "where the item came from")
}

func wordsFlag(flags *flag.FlagSet, fields map[string]any, name, field, usage string) {
	flags.Func(name, usage, func(value string) error {
		fields[field] = wordsIn(value)
		return nil
	})
}

// wordsIn answers nil for no word, as when nothing was given, so that a field that was emptied is no change.
func wordsIn(value string) []string {
	if words := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' }); len(words) > 0 {
		return words
	}
	return nil
}

// tagsIn takes the tags apart at their commas alone, so that a space inside one is refused with the rule of a tag.
func tagsIn(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func textFlag(flags *flag.FlagSet, fields map[string]any, name, field, usage string) {
	flags.Func(name, usage, func(value string) error {
		fields[field] = value
		return nil
	})
}

func listFlag(flags *flag.FlagSet, fields map[string]any, name, field, usage string) {
	var given []string
	flags.Func(name, usage+"; given more than once, each is an item of a list", func(value string) error {
		given = append(given, value)
		fields[field] = value
		if len(given) > 1 {
			fields[field] = markdownList(given)
		}
		return nil
	})
}

// A text that is already a list gives its own items, instead of a list inside an item.
func markdownList(texts []string) string {
	var items []string
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if !strings.HasPrefix(text, "- ") {
			text = "- " + strings.ReplaceAll(strings.ReplaceAll(text, "\n", "\n  "), "\n  \n", "\n\n")
		}
		items = append(items, text)
	}
	return strings.Join(items, "\n")
}
