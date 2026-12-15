package main

import (
	"flag"
	"fmt"
	"io"
	"os"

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
	content, err := readFrom(*from)
	if err != nil {
		return err
	}
	change := core.TextChange{Project: *project, Label: positional[0], Type: recordType, Text: string(content), Append: *appended}
	if !*appended {
		read, err := workspace.ReadText(core.ItemLabels{Project: *project, Label: positional[0], Type: recordType})
		if err != nil {
			return err
		}
		change.Version = read.Version
	}
	text, err := workspace.ChangeText(change)
	if err != nil {
		return err
	}
	return writeRecord(stdout, *output, text, printf(stdout, "The text of %s %q is written in %s.\n", text.Type, text.Label, text.Path))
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
