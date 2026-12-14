package main

import (
	"fmt"
	"os"
)

const usage = `usage: xp mcp

  mcp   start the MCP server over standard input and output`

func main() {
	if len(os.Args) != 2 || os.Args[1] != "mcp" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
}
