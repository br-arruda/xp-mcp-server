// Package userhome answers the folder of the user, the one under which xp keeps its configuration and its records
// and finds those of the assistants, for every part of xp.
package userhome

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Folder is HOME. cmd and PowerShell set no HOME on Windows, and there the profile of the user stands for it, as it
// does for Go, git and the assistants.
func Folder() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	if runtime.GOOS != "windows" {
		return "", errors.New("HOME is not set")
	}
	if profile := os.Getenv("USERPROFILE"); profile != "" {
		return profile, nil
	}
	return "", errors.New("HOME is not set, nor USERPROFILE")
}

// Within answers the path that text names when it is written from the folder of the user, as ~ alone or ~ and a
// slash of the system: on Windows both slashes are.
func Within(home, text string) (string, bool) {
	rest, fromHome := strings.CutPrefix(text, "~")
	if !fromHome || rest != "" && !os.IsPathSeparator(rest[0]) {
		return "", false
	}
	return filepath.Join(home, rest), true
}
