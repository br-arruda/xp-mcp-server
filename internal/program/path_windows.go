package program

import (
	"os"
	"os/exec"
	"path/filepath"
)

// inPath answers the first file that a folder named in the PATH has for the program. Windows looks first in the folder
// where a program runs, which the PATH does not name, and go answers that file as it answers one of a relative entry:
// xp would offer the person, as their git, one that a repository carries. So only the entries of the PATH are asked,
// each with its folder before the name, which is how go looks in no other place; an empty entry names no folder there.
func inPath(name string) string {
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if folder == "" {
			continue
		}
		if found, err := exec.LookPath(folder + string(filepath.Separator) + name); err == nil {
			return found
		}
	}
	return ""
}
