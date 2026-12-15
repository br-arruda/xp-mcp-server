package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = `usage: %s <subcommand> [flags] [arguments]

  mcp                                                                                             start the MCP server over standard input and output
  backlog [--project <label>]                                                                     print the open backlog of the project
  status [--project <label>] [--reason <text>] [--discovery <text>] [--by <who>] <label> <status>  change the status of a story or spike; a discard needs --reason, concluding a spike needs --discovery`

type misuse struct{ reason string }

func (m misuse) Error() string { return m.reason }

type subcommand func(args []string, stdout io.Writer) error

var subcommands = map[string]subcommand{
	"mcp":     serveMCP,
	"backlog": printBacklog,
	"status":  changeStatus,
}

func main() {
	os.Exit(run(filepath.Base(os.Args[0]), os.Args[1:], os.Stdout, os.Stderr))
}

func run(name string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return printUsage(name, stderr)
	}
	if slices.Contains([]string{"-h", "-help", "--help"}, args[0]) {
		return printHelp(name, stdout)
	}
	if subcommands[args[0]] == nil {
		_, _ = fmt.Fprintf(stderr, "%s: unknown subcommand %q\n", name, args[0])
		return printUsage(name, stderr)
	}
	err := subcommands[args[0]](args[1:], stdout)
	if errors.Is(err, flag.ErrHelp) {
		return printHelp(name, stdout)
	}
	var wrongUse misuse
	if errors.As(err, &wrongUse) {
		_, _ = fmt.Fprintf(stderr, "%s %s: %s\n", name, args[0], wrongUse.reason)
		return printUsage(name, stderr)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s %s: %v\n", name, args[0], err)
		return 1
	}
	return 0
}

func printUsage(name string, stderr io.Writer) int {
	_, _ = fmt.Fprintf(stderr, usage+"\n", name)
	return 2
}

func printHelp(name string, stdout io.Writer) int {
	if _, err := fmt.Fprintf(stdout, usage+"\n", name); err != nil {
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
	reason := flags.String("reason", "", "why the item is discarded")
	discovery := flags.String("discovery", "", "what the spike found out")
	by := flags.String("by", "", "who makes the change")
	if err := parse(flags, args, "<label>", "<status>"); err != nil {
		return err
	}
	workspace, err := openWorkspace()
	if err != nil {
		return err
	}
	read, err := workspace.ReadItem(core.ItemLabels{Project: *project, Label: flags.Arg(0)})
	if err != nil {
		return err
	}
	item, err := workspace.ChangeItemStatus(core.StatusChange{
		Project: *project, Label: flags.Arg(0), Version: read.Version, Status: flags.Arg(1),
		Reason: *reason, Discovery: *discovery, By: *by,
	})
	var refused core.ArgumentError
	if errors.As(err, &refused) {
		return errors.New(refused.Before + "--" + refused.Argument + refused.After)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s %q of iteration %q is now %s.\n",
		strings.ToUpper(item.Type[:1])+item.Type[1:], item.Label, item.Iteration, item.Status)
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
