// Package program calls the programs that xp depends on.
package program

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// What was found holds only for the PATH it was found in.
type search struct{ name, path string }

var found sync.Map

// Command calls a program by its full path, which is looked for once in a run. What stops it from being found
// is the error of running the command.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	path, err := find(name)
	cmd := exec.CommandContext(ctx, path, args...)
	if err != nil {
		cmd.Err = err
	}
	return cmd
}

// A failure is not kept, because a server goes on running while the person installs what was missing.
func find(name string) (string, error) {
	wanted := search{name, os.Getenv("PATH")}
	if path, known := found.Load(wanted); known {
		return path.(string), nil
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	// GODEBUG can turn off the refusal that LookPath makes.
	if !filepath.IsAbs(path) {
		return "", &exec.Error{Name: name, Err: exec.ErrDot}
	}
	found.Store(wanted, path)
	return path, nil
}
