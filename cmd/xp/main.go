package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = `usage: xp <subcommand> [flags] [arguments]

  mcp                                                                        start the MCP server over standard input and output
  backlog [--project <label>]                                                print the open backlog of the project
  status [--project <label>] [--reason <text>] <iteration> <story> <status>  change the status of a story; a discard needs --reason`

type misuse struct{ reason string }

func (m misuse) Error() string { return m.reason }

type subcommand func(args []string, stdout io.Writer) error

var subcommands = map[string]subcommand{
	"mcp":     serveMCP,
	"backlog": printBacklog,
	"status":  changeStatus,
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return printUsage(stderr)
	}
	if slices.Contains([]string{"-h", "-help", "--help"}, args[0]) {
		return printHelp(stdout)
	}
	if subcommands[args[0]] == nil {
		_, _ = fmt.Fprintf(stderr, "xp: unknown subcommand %q\n", args[0])
		return printUsage(stderr)
	}
	err := subcommands[args[0]](args[1:], stdout)
	if errors.Is(err, flag.ErrHelp) {
		return printHelp(stdout)
	}
	var wrongUse misuse
	if errors.As(err, &wrongUse) {
		_, _ = fmt.Fprintf(stderr, "xp %s: %s\n", args[0], wrongUse.reason)
		return printUsage(stderr)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "xp %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

func printUsage(stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, usage)
	return 2
}

func printHelp(stdout io.Writer) int {
	if _, err := fmt.Fprintln(stdout, usage); err != nil {
		return 1
	}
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
	return server.New(workingDir).Run(context.Background(), &mcp.StdioTransport{})
}

func printBacklog(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("backlog", flag.ContinueOnError)
	project := flags.String("project", "", "label of the project")
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	backlog, err := workspace.ReadBacklog(*project)
	if err != nil {
		return err
	}
	return writeBacklog(stdout, backlog)
}

func changeStatus(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	project := flags.String("project", "", "label of the project")
	reason := flags.String("reason", "", "why the story is discarded")
	if err := parse(flags, args, "<iteration>", "<story>", "<status>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	story, err := workspace.ChangeStoryStatus(core.StatusChange{
		Project: *project, Iteration: flags.Arg(0), Label: flags.Arg(1), Status: flags.Arg(2), Reason: *reason,
	})
	switch {
	case errors.Is(err, core.ErrDiscardWithoutReason):
		return errors.New("discarding a story needs --reason")
	case errors.Is(err, core.ErrReasonWithoutDiscard):
		return errors.New("--reason applies only to a discard")
	case err != nil:
		return err
	}
	_, err = fmt.Fprintf(stdout, "Story %q of iteration %q is now %s.\n", story.Label, story.Iteration, story.Status)
	return err
}

func parse(flags *flag.FlagSet, args []string, arguments ...string) error {
	flags.SetOutput(io.Discard)
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	if err != nil {
		return misuse{err.Error()}
	}
	if len(arguments) == 0 && flags.NArg() > 0 {
		return misuse{"unexpected argument " + flags.Arg(0)}
	}
	if flags.NArg() != len(arguments) {
		return misuse{"needs " + strings.Join(arguments, " ")}
	}
	return nil
}

func openWorkspace() (core.Workspace, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return core.Workspace{}, err
	}
	return core.OpenWorkspace(workingDir)
}
