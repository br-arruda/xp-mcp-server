package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func editTextFlags(flags *flag.FlagSet) (project *string, output *outputFormat, from *string, appended *bool) {
	return projectFlag(flags), outputFlag(flags),
		flags.String("from", "", "write the content of this `file`, or of the standard input for -, in place of opening your editor"),
		flags.Bool("append", false, "add the content of --from to the end of the text instead of replacing it")
}

func editText(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit text", flag.ContinueOnError)
	project, output, from, appended := editTextFlags(flags)
	recordType, positional, err := parseTyped(flags, args, textTypeWords, numberArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without --from it opens your editor on the text and writes what was saved. " + draftNote
		return asked
	}
	if err != nil {
		return err
	}
	if *appended && *from == "" {
		return misuse{"--append adds the content of --from to the end of the text, so it needs --from"}
	}
	workspace, err := openToChange()
	if err != nil {
		return err
	}
	name := core.ItemName{Project: *project, Number: positional[0], Type: recordType}
	change := core.TextChange{Project: *project, Number: positional[0], Type: recordType, Append: *appended}
	if *from == "" {
		return editTextInEditor(workspace, name, change, *output, stdout)
	}
	if *appended {
		return appendText(workspace, change, *from, *output, stdout)
	}
	read, err := workspace.ReadText(name)
	if err != nil {
		return err
	}
	content, err := readFrom(*from)
	if err != nil {
		return err
	}
	change.Text = string(content)
	text, err := changeReadText(workspace, read, change)
	if err != nil {
		return err
	}
	return writeText(stdout, *output, text)
}

func appendText(workspace core.Workspace, change core.TextChange, from string, output outputFormat, stdout io.Writer) error {
	content, err := readFrom(from)
	if err != nil {
		return err
	}
	change.Text = string(content)
	text, err := workspace.ChangeText(change)
	if err != nil {
		return err
	}
	return writeText(stdout, output, text)
}

func editTextInEditor(workspace core.Workspace, name core.ItemName, change core.TextChange, output outputFormat, stdout io.Writer) error {
	read, err := workspace.ReadText(name)
	if err != nil {
		return err
	}
	record := fmt.Sprintf("%s %d", read.Type, read.Number)
	return editing{
		opened: texts{"": {Text: read.Text}}, named: "the text of " + record, otherwise: "give the text with --from", stdout: stdout,
		draft: func() (string, error) { return workspace.NewDraft(read.Project, record) },
		write: func(saved texts) (func() error, error) {
			change.Text, change.ByHand = saved[""].Text, true
			text, err := changeReadText(workspace, read, change)
			return func() error { return writeText(stdout, output, text) }, core.OfText(err, change.Text)
		},
	}.run()
}

// The text a person reads is where the text is now, not the text itself as JSON, which is for an assistant.
func changeReadText(workspace core.Workspace, read core.Text, change core.TextChange) (core.Text, error) {
	change.Version = read.Version
	text, err := workspace.ChangeText(change)
	var stale core.StaleText
	if !errors.As(err, &stale) {
		return text, err
	}
	return core.Text{}, errors.New(stale.Changed() + ".\nThe text is now in " + stale.Current.Path + ".")
}

func writeText(stdout io.Writer, output outputFormat, text core.Text) error {
	return writeRecord(stdout, output, text, printf(stdout, "The text of %s %d is written in %s.\n", text.Type, text.Number, text.Path))
}

func readFrom(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the text to write cannot be read: %w", err)
	}
	return content, nil
}
