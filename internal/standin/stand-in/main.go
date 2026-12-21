// The program of a stand-in: package standin copies it to where a test wants a program.
// No other package ends with the name of its folder: the tests of all are compiled into one folder, each binary
// named after the last word of the path of its package.
package main

import (
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func main() {
	os.Exit(standin.Run())
}
