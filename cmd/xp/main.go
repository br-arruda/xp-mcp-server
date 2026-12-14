package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = `usage: xp mcp

  mcp   start the MCP server over standard input and output`

var errMisused = errors.New("the command line was misused")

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
	if len(args) == 0 || subcommands[args[0]] == nil {
		return printUsage(stderr)
	}
	err := subcommands[args[0]](args[1:], stdout)
	if errors.Is(err, errMisused) {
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

func serveMCP(args []string, _ io.Writer) error {
	if len(args) != 0 {
		return errMisused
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
	if err := flags.Parse(args); err != nil {
		return errMisused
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
	if err := flags.Parse(args); err != nil || flags.NArg() != 3 {
		return errMisused
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	story, err := workspace.ChangeStoryStatus(core.StatusChange{
		Project: *project, Iteration: flags.Arg(0), Label: flags.Arg(1), Status: flags.Arg(2), Reason: *reason,
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Story %q of iteration %q is now %s.\n", story.Label, story.Iteration, story.Status)
	return err
}

func openWorkspace() (core.Workspace, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return core.Workspace{}, err
	}
	return core.OpenWorkspace(workingDir)
}
