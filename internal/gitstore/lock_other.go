//go:build !windows

package gitstore

import "errors"

// Only a test that has xp serve a person on Windows reaches this, and it says which processes run.
func runningProcesses() ([]process, error) {
	return nil, errors.New("xp lists the processes that run only on Windows")
}
