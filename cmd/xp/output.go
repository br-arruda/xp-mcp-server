package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"go.yaml.in/yaml/v4"
)

type outputFormat string

// outputChoice is the flag of a command, which takes only the formats that its answer can have.
type outputChoice struct {
	chosen outputFormat
	offers []string
}

func (c *outputChoice) String() string { return string(c.chosen) }

func (c *outputChoice) Set(value string) error {
	if outputFormat(value).isOfSheets() && !slices.Contains(c.offers, value) {
		return errors.New("the answer of this command is not a table; use " + c.inWords())
	}
	if !slices.Contains(c.offers, value) {
		return errors.New("use " + c.inWords())
	}
	c.chosen = outputFormat(value)
	return nil
}

func (c *outputChoice) inWords() string {
	last := len(c.offers) - 1
	return strings.Join(c.offers[:last], ", ") + " or " + c.offers[last]
}

func outputFlag(flags *flag.FlagSet) *outputFormat {
	return offer(flags, "text", "json", "yaml")
}

func outputFlagOfAList(flags *flag.FlagSet) *outputFormat {
	return offer(flags, "text", "json", "yaml", string(csvFormat), string(tsvFormat))
}

func offer(flags *flag.FlagSet, formats ...string) *outputFormat {
	choice := &outputChoice{chosen: "text", offers: formats}
	flags.Var(choice, "output", "`format` to print in: "+choice.inWords())
	return &choice.chosen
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
	write := func() error {
		// The settings have the project in their title.
		_, isNamed := record.(core.Settings)
		if label := opened.WroteIn(); label != "" && !isNamed && asText != nil {
			if organization := opened.OrganizationToTell(); organization != "" {
				label += " of the organization " + organization
			}
			if err := printf(w, "In project %s:\n", inline(label))(); err != nil {
				return err
			}
		}
		if asText == nil {
			return nil
		}
		return asText()
	}
	if format != "text" {
		write = func() error {
			return writeData(w, func(data io.Writer) error { return writeForAProgram(data, format, record) })
		}
	}
	err := write()
	noticesAreTold, answerIsLost = format != "text" && err == nil, err != nil
	return err
}

// writeData keeps every byte for a program. At a terminal there is none to read it, and a text could command it.
func writeData(w io.Writer, write func(io.Writer) error) error {
	var data strings.Builder
	if err := write(&data); err != nil {
		return err
	}
	printed := data.String()
	if isReadByAPerson(w) {
		printed = visible(printed)
	}
	_, err := io.WriteString(w, printed)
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
