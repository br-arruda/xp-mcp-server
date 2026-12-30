package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func editItem(args []string, stdout io.Writer) error {
	if rest, named := withoutType(args, textType, func(flags *flag.FlagSet) { editTextFlags(flags) }); named {
		return editText(rest, stdout)
	}
	if rest, named := withoutType(args, settingsType, func(flags *flag.FlagSet) { editSettingsFlags(flags) }); named {
		return editSettings(rest, stdout)
	}
	if rest, named := withoutType(args, iterationType, func(flags *flag.FlagSet) { editIterationFlags(flags) }); named {
		return editIteration(rest, stdout)
	}
	if rest, named := withoutType(args, projectType, func(flags *flag.FlagSet) { folderFlags(flags) }); named {
		return editProject(rest, stdout)
	}
	if rest, named := withoutType(args, themesType, func(flags *flag.FlagSet) { themesFlags(flags) }); named {
		return editThemes(rest, stdout)
	}
	flags := flag.NewFlagSet("edit", flag.ContinueOnError)
	project, output, fields := editFlags(flags)
	marks := marksFlags(flags)
	itemType, positional, err := parseItem(flags, args, numberArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without field flags it opens your editor on the whole file of the item, the fields on top and the text below, and writes what was saved. " + draftNote + " " +
			`All the items of an iteration, or of the project, are opened together, as a folder, with "xp edit iteration <number>" and "xp edit project". ` +
			`The text alone of a story, a spike, a bug or an iteration is edited with "xp edit text [story|spike|bug|iteration] <number>", ` +
			`where an artifact of the project lives with "xp edit settings --storage <repository|local> --path <path> <artifact>", ` +
			`the language of the records with "xp edit settings --mode <repository|user|fixed> [--language <name>] language", ` +
			`whether the work uses git worktrees with "xp edit settings --mode <used|none> worktrees", ` +
			`whether the records are public with "xp edit settings --mode <private|public> visibility", ` +
			`when the texts for others cite an item with "xp edit settings --mode <when_public|always|never> citations", ` +
			`the heading of a section with "xp edit settings --heading <text> <section>", ` +
			`the themes that an earlier xp wrote become tags with "xp edit themes --to-tags", ` +
			`and the programs that xp calls on this host are confirmed with "xp edit settings --program <name>=<path>".`
		return asked
	}
	if err != nil {
		return err
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	name := core.ItemName{Project: *project, Number: positional[0], Type: itemType}
	if len(fields) == 0 && marks.AreNone() {
		return editInEditor(workspace, name, *output, stdout)
	}
	read, err := workspace.ReadItem(name)
	if err != nil {
		return err
	}
	change := core.ItemChange{Project: *project, Number: positional[0], Fields: fields, Marks: *marks}
	item, err := changeItem(workspace, read, change)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, item, inMarkdown(stdout, func(w io.Writer) error { return writeItem(w, item) }))
}

const codeUsage = "where a spike has its code in the repository of the code: `<branch>@<commit>`, and :<folder> after it when the folder is not the usual one"

func editFlags(flags *flag.FlagSet) (project *string, output *outputFormat, fields map[string]any) {
	project, output, fields = projectFlag(flags), outputFlag(flags), map[string]any{}
	textFlag(flags, fields, "title", "title", "the new title")
	criteriaFlag(flags, fields)
	flags.Func("points", pointsUsage+`; "" takes it away`, func(value string) error {
		if value == "" {
			fields["points"] = value
			return nil
		}
		return setPoints(fields, value)
	})
	spikeFlags(flags, fields)
	evidenceFlag(flags, fields)
	textFlag(flags, fields, "findings", "findings", "the findings of a bug so far, one markdown text: the path followed, with what was ruled out and how, and the root cause")
	textFlag(flags, fields, "code", "code", codeUsage)
	textFlag(flags, fields, "decisions", "decisions", `all the decisions taken on the way, each with its reason, or "none"`)
	textFlag(flags, fields, "result", "result", "what came out, in a few lines")
	textFlag(flags, fields, "blocked", "blocked", `the reason why the item waits for something outside the records, such as a person, a machine or a service; "" takes the block away`)
	commonFlags(flags, fields)
	return project, output, fields
}

func marksFlags(flags *flag.FlagSet) *core.Marks {
	marks := &core.Marks{}
	placesFlag := func(name, usage string, places *[]int) {
		flags.Func(name, usage, func(value string) error {
			for _, text := range strings.Split(value, ",") {
				place, err := strconv.Atoi(strings.TrimSpace(text))
				if err != nil {
					return errors.New(`give the places of the criteria in their section, such as "1,3"`)
				}
				*places = append(*places, place)
			}
			return nil
		})
	}
	placesFlag("met", `mark as met the acceptance criteria in these places, from 1, such as "1,3"`, &marks.Met)
	placesFlag("not-met", "mark as not met the acceptance criteria in these places", &marks.NotMet)
	flags.StringVar(&marks.ValidatedOn, "validated-on", "", "the `day`, as 2026-12-17, on which the client validated the criteria of --met that start with (client)")
	return marks
}

func editInEditor(workspace core.Workspace, name core.ItemName, output outputFormat, stdout io.Writer) error {
	read, err := workspace.ReadItemFile(name)
	if err != nil {
		return err
	}
	named := fmt.Sprintf("%s %d", read.Item.Type, read.Item.Number)
	return editing{
		opened: texts{"": {Text: read.Content}}, named: named, otherwise: "give the fields to change as flags", stdout: stdout,
		draft: func() (string, error) { return workspace.NewDraft(read.Item.Project, named) },
		write: func(saved texts) (func() error, error) {
			item, err := workspace.ChangeItemFile(core.FileChange{Project: name.Project, Number: name.Number, Read: read.Content, Content: saved[""].Text})
			return func() error {
				return writeRecord(stdout, output, item, inMarkdown(stdout, func(w io.Writer) error { return writeItem(w, item) }))
			}, err
		},
	}.run()
}

func changeItem(workspace core.Workspace, read core.Item, change core.ItemChange) (core.Item, error) {
	change.Version = read.Version
	item, err := workspace.ChangeItem(change)
	return item, shownIfStale(workspace, read, change.Project, err)
}

// The core refuses a stale version with the item as JSON; a person reads it as xp show prints it.
func shownIfStale(workspace core.Workspace, read core.Item, project string, err error) error {
	if _, taken := errors.AsType[core.AlreadyInProgress](err); err == nil || taken {
		return err
	}
	current, readErr := workspace.ReadItem(core.ItemName{Project: project, Number: strconv.Itoa(read.Number)})
	if readErr != nil || current.Version == read.Version {
		return err
	}
	var shown strings.Builder
	if err := writeItem(&shown, current); err != nil {
		return err
	}
	return fmt.Errorf("%s %d changed since it was read, and nothing was changed; this is the %s now:\n%s",
		current.Type, current.Number, current.Type, strings.TrimSuffix(visible(shown.String()), "\n"))
}
