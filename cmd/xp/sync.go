package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func syncRecords(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("sync", flag.ContinueOnError)
	ofOrganization(flags)
	output := outputFlag(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	workspace, err := openToWrite()
	if err != nil {
		return err
	}
	synced, refused := workspace.Sync()
	if refused != nil && len(synced.Done) == 0 {
		return refused
	}
	err = writeRecord(stdout, *output, synced, func() error {
		_, err := fmt.Fprintln(stdout, strings.Join(append(synced.Sentences(commitFor(stdout)), synced.Conflicts...), "\n"))
		return err
	})
	if refused != nil {
		return refused
	}
	if err == nil && len(synced.Conflicts) > 0 {
		return errMergeOpen
	}
	return err
}

// errMergeOpen makes the command fail with nothing more to print: the files to correct are its answer.
var errMergeOpen = errors.New("a merge of the records is open")

// commitFor answers how to show a commit: where a person can click, the link goes behind the name.
func commitFor(out io.Writer) func(core.Commit) string {
	if !isTerminal(out) {
		return core.PlainCommit
	}
	return linkedCommit
}

func linkedCommit(commit core.Commit) string {
	if commit.URL == "" {
		return commit.SHA
	}
	linked := "\x1b]8;;" + visible(commit.URL) + "\x1b\\" + commit.SHA + "\x1b]8;;\x1b\\"
	madeByXP = append(madeByXP, linked)
	return linked
}

func isTerminal(out io.Writer) bool {
	file, isFile := fileOf(out).(*os.File)
	return isFile && isDeviceOfAPerson(file) && showsStyle(runtime.GOOS, os.Getenv("TERM"), func() bool { return obeysSequences(file) })
}

// showsStyle is what TERM says where a terminal says what it is there, and dumb is of no style on any system. A console
// of Windows answers for itself: it sets no TERM, and one that a shell or a person set says nothing of a console that
// prints the sequences as text.
func showsStyle(system, kind string, isConsole func() bool) bool {
	if kind == "dumb" {
		return false
	}
	return kind != "" && system != "windows" || isConsole()
}
