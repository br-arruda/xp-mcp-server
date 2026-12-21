//go:build windows

// Probe answers the uncertainties of the spike of the port to Windows, one subcommand each. It is disposable.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	base := strings.ToLower(filepath.Base(os.Args[0]))
	switch {
	case strings.HasPrefix(base, "fake-editor"):
		fakeEditor()
		return
	case base == "xp" || base == "xp.exe":
		whoAmI()
		return
	}
	if len(os.Args) < 2 {
		fmt.Println("usage: probe <locks|tree|gitnul|editor|args|open-files|links|terminal>")
		os.Exit(2)
	}
	rest := os.Args[2:]
	switch os.Args[1] {
	case "locks":
		locks()
	case "hold-lock":
		holdLock(rest)
	case "tree":
		tree()
	case "hang":
		hang(rest)
	case "spawn":
		spawn(rest)
	case "job-holder":
		jobHolder(rest)
	case "gitnul":
		gitNul()
	case "editor":
		editor()
	case "args":
		argsProbe()
	case "open-files":
		openFiles()
	case "hold-file":
		holdFile(rest)
	case "links":
		links()
	case "links-inner":
		linksInner(rest)
	case "links-only":
		linksOnly(rest)
	case "terminal":
		terminal()
	case "console":
		console()
	case "pipe":
		pipe(rest)
	default:
		fmt.Println("unknown probe", os.Args[1])
		os.Exit(2)
	}
}

func say(number int, format string, values ...any) {
	fmt.Printf("SPIKE-%02d: "+format+"\n", append([]any{number}, values...)...)
}

// errText gives the number of the system beside the words, since the words change with the language of Windows.
func errText(err error) string {
	if err == nil {
		return "ok"
	}
	if number, isNumber := errors.AsType[syscall.Errno](err); isNumber {
		return fmt.Sprintf("errno=%d %q", uintptr(number), err.Error())
	}
	return fmt.Sprintf("%q", err.Error())
}

func must[T any](value T, err error) T {
	if err != nil {
		fmt.Println("probe failed:", err)
		panic(err)
	}
	return value
}

func self() string { return must(os.Executable()) }

func waitFor(what string, limit time.Duration, done func() bool) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if done() {
			return true
		}
	}
	fmt.Println("probe: timed out waiting for", what)
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func copyFile(from, to string) {
	must(0, os.MkdirAll(filepath.Dir(to), 0o755))
	must(0, os.WriteFile(to, must(os.ReadFile(from)), 0o755))
}

// pipe <program> <args...>: runs it as xp runs pre-commit, with its output in a pipe, and counts the ends of line.
func pipe(args []string) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), os.Getenv("SPIKE_PIPE_ENV"))
	started := time.Now()
	output, err := cmd.CombinedOutput()
	windowsEnds := bytes.Count(output, []byte("\r\n"))
	say(11, "piped %q -> %s took=%v bytes=%d lines-ending-in-CRLF=%d lines-ending-in-LF-alone=%d lone-CR=%d",
		args, errText(err), time.Since(started).Round(time.Millisecond), len(output), windowsEnds, bytes.Count(output, []byte("\n"))-windowsEnds, bytes.Count(output, []byte("\r"))-windowsEnds)
	for _, line := range strings.SplitAfter(string(output), "\n") {
		say(11, "  %q", line)
	}
}
