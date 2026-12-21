// The program of a stand-in: package standin copies it to where a test wants a program.
package main

import (
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func main() {
	os.Exit(standin.Run())
}
