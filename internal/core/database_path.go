package core

import "path/filepath"

func DatabasePath(home, organization, repository, project string) string {
	return filepath.Join(home, ".local", "share", "xp", organization, repository, project, "xp.db")
}
