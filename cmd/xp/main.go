package main

import (
	"context"
	"fmt"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = `usage: xp mcp

  mcp   start the MCP server over standard input and output`

func main() {
	if len(os.Args) != 2 || os.Args[1] != "mcp" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	workingDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "xp mcp:", err)
		os.Exit(1)
	}
	if err := server.New(workingDir).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, "xp mcp:", err)
		os.Exit(1)
	}
}
