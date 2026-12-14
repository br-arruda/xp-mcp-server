package main

import (
	"context"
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

const (
	succeeded = 0
	refused   = 1
	misused   = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return printUsage(stderr)
	}
	switch args[0] {
	case "mcp":
		if len(args) != 1 {
			return printUsage(stderr)
		}
		return serveMCP(stderr)
	case "backlog":
		return printBacklog(args[1:], stdout, stderr)
	default:
		return printUsage(stderr)
	}
}

func printUsage(stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, usage)
	return misused
}

func serveMCP(stderr io.Writer) int {
	workingDir, err := os.Getwd()
	if err != nil {
		return refuse(stderr, "mcp", err)
	}
	if err := server.New(workingDir).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		return refuse(stderr, "mcp", err)
	}
	return succeeded
}

func printBacklog(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("backlog", flag.ContinueOnError)
	project := flags.String("project", "", "label of the project")
	if err := flags.Parse(args); err != nil {
		return printUsage(stderr)
	}
	workspace, err := openWorkspace()
	if err != nil {
		return refuse(stderr, "backlog", err)
	}
	backlog, err := workspace.ReadBacklog(*project)
	if err != nil {
		return refuse(stderr, "backlog", err)
	}
	if err := writeBacklog(stdout, backlog); err != nil {
		return refuse(stderr, "backlog", err)
	}
	return succeeded
}

func openWorkspace() (core.Workspace, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return core.Workspace{}, err
	}
	return core.OpenWorkspace(workingDir)
}

func refuse(stderr io.Writer, subcommand string, err error) int {
	_, _ = fmt.Fprintf(stderr, "xp %s: %v\n", subcommand, err)
	return refused
}
