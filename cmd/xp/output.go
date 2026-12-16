package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v4"
)

type outputFormat string

func (f *outputFormat) String() string { return string(*f) }

func (f *outputFormat) Set(value string) error {
	if !slices.Contains([]string{"text", "json", "yaml"}, value) {
		return errors.New("use text, json or yaml")
	}
	*f = outputFormat(value)
	return nil
}

func outputFlag(flags *flag.FlagSet) *outputFormat {
	format := outputFormat("text")
	flags.Var(&format, "output", "`format` to print in: text, json or yaml")
	return &format
}

func printf(w io.Writer, format string, args ...any) func() error {
	return func() error {
		_, err := fmt.Fprintf(w, format, args...)
		return err
	}
}

// The record goes through JSON first so that json and yaml carry the same fields, named as the
// tools of the MCP server name them.
func writeRecord(w io.Writer, format outputFormat, record any, asText func() error) error {
	write := asText
	if format != "text" {
		write = func() error { return writeForAProgram(w, format, record) }
	}
	err := write()
	noticesAreTold, answerIsLost = format != "text" && err == nil, err != nil
	return err
}

func writeForAProgram(w io.Writer, format outputFormat, record any) error {
	asJSON, err := opened.WithNotices(record)
	if err != nil {
		return err
	}
	if format == "json" {
		var indented bytes.Buffer
		if err := json.Indent(&indented, asJSON, "", "  "); err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, indented.String())
		return err
	}
	var generic any
	if err := json.Unmarshal(asJSON, &generic); err != nil {
		return err
	}
	asYAML, err := yaml.Dump(generic)
	if err != nil {
		return err
	}
	_, err = w.Write(asYAML)
	return err
}
