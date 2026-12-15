package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func editTextFlags(flags *flag.FlagSet) (project *string, output *outputFormat, from *string, appended *bool) {
	return projectFlag(flags), outputFlag(flags),
		flags.String("from", "", "write the content of this `file`, or of the standard input for -, in place of opening $EDITOR"),
		flags.Bool("append", false, "add the content of --from to the end of the text instead of replacing it")
}

func editText(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("edit text", flag.ContinueOnError)
	project, output, from, appended := editTextFlags(flags)
	recordType, positional, err := parseTyped(flags, args, textTypeWords, labelArgument)
	var asked help
	if errors.As(err, &asked) {
		asked.note = "Without --from it opens $EDITOR on the text and writes what was saved."
		return asked
	}
	if err != nil {
		return err
	}
	if *appended && *from == "" {
		return misuse{"--append adds the content of --from to the end of the text, so it needs --from"}
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	labels := core.ItemLabels{Project: *project, Label: positional[0], Type: recordType}
	change := core.TextChange{Project: *project, Label: positional[0], Type: recordType, Append: *appended}
	if *from == "" {
		return editTextInEditor(workspace, labels, change, *output, stdout)
	}
	content, err := readFrom(*from)
	if err != nil {
		return err
	}
	change.Text = string(content)
	var text core.Text
	if *appended {
		text, err = workspace.ChangeText(change)
	} else {
		text, err = replaceText(workspace, labels, change)
	}
	if err != nil {
		return err
	}
	return writeText(stdout, *output, text)
}

func editTextInEditor(workspace core.Workspace, labels core.ItemLabels, change core.TextChange, output outputFormat, stdout io.Writer) error {
	read, err := workspace.ReadText(labels)
	if err != nil {
		return err
	}
	named := fmt.Sprintf("the text of %s %q", read.Type, read.Label)
	return inEditor([]byte(read.Text), "xp-edit-*.md", named, "give the text with --from", stdout, func(saved []byte) (func() error, error) {
		change.Text = string(saved)
		text, err := changeReadText(workspace, read, change)
		return func() error { return writeText(stdout, output, text) }, err
	})
}

func replaceText(workspace core.Workspace, labels core.ItemLabels, change core.TextChange) (core.Text, error) {
	read, err := workspace.ReadText(labels)
	if err != nil {
		return core.Text{}, err
	}
	return changeReadText(workspace, read, change)
}

// The core refuses a stale version with the text as JSON; a person reads the text as it is.
func changeReadText(workspace core.Workspace, read core.Text, change core.TextChange) (core.Text, error) {
	change.Version = read.Version
	text, err := workspace.ChangeText(change)
	if err == nil {
		return text, nil
	}
	current, readErr := workspace.ReadText(core.ItemLabels{Project: change.Project, Label: change.Label, Type: change.Type})
	if readErr != nil || current.Version == read.Version {
		return core.Text{}, err
	}
	return core.Text{}, fmt.Errorf("the text of %s %q changed since it was read, and nothing was changed; this is the text now:\n%s",
		current.Type, current.Label, strings.TrimSuffix(current.Text, "\n"))
}

func writeText(stdout io.Writer, output outputFormat, text core.Text) error {
	return writeRecord(stdout, output, text, printf(stdout, "The text of %s %q is written in %s.\n", text.Type, text.Label, text.Path))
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
