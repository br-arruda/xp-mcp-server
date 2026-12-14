package core

import "path/filepath"

const databaseFile = "xp.db"

func DatabasePath(home, organization, repository, project string) string {
	return filepath.Join(repositoryFolder(home, organization, repository), project, databaseFile)
}

func repositoryFolder(home, organization, repository string) string {
	return filepath.Join(home, ".local", "share", "xp", organization, repository)
}
