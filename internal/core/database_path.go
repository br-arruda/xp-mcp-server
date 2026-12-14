package core

import "path/filepath"

func DatabasePath(home, organization, repository string) string {
	return filepath.Join(home, ".local", "share", "xp", organization, repository, "xp.db")
}
