package core

import (
	"os"
	"strings"
)

// hostName answers the name of the machine, or the one that XP_HOST gives where that name says nothing to a
// person, as in a container. The name is a field of a record, so it takes one line.
func hostName() (string, error) {
	if given := strings.Join(strings.Fields(os.Getenv("XP_HOST")), " "); given != "" {
		return given, nil
	}
	return os.Hostname()
}
