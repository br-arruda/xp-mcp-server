// Command xp-dev starts the xp of this clone in the home of trial that is beside it, whatever home the session has, so
// that a build in development never writes in the records of the person. `mise run install-dev` makes the place, and no
// release has this program.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
)

func main() {
	started, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "xp-dev:", err)
		os.Exit(1)
	}
	os.Exit(run(started, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(started string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	home := filepath.Join(filepath.Dir(started), "home")
	xp := exec.Command(programIn(home), args...)
	// xp names itself, in what it gives to paste, by what it was called by: the program in the home would leave it.
	xp.Args[0] = started
	xp.Env = append(os.Environ(),
		"HOME="+home, "USERPROFILE="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		"CODEX_HOME="+filepath.Join(home, ".codex"),
		"GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"),
		// The project and the organization of the session are among the records of the person, and not among those of trial.
		"XP_PROJECT=", "XP_ORGANIZATION=")
	xp.Stdin, xp.Stdout, xp.Stderr = stdin, stdout, stderr
	// The terminal interrupts both, and xp decides how it ends.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	err := xp.Run()
	if ended, ran := errors.AsType[*exec.ExitError](err); ran {
		return ended.ExitCode()
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "xp-dev: %v; `mise run install-dev` makes the place of trial\n", err)
		return 1
	}
	return 0
}

func programIn(home string) string {
	name := "xp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(home, name)
}
