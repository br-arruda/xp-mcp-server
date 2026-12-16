package core

import "os"

// hostName answers the name of the machine, or the one that XP_HOST gives where that name says nothing to a
// person, as in a container.
func hostName() (string, error) {
	if given := os.Getenv("XP_HOST"); given != "" {
		return given, nil
	}
	return os.Hostname()
}
