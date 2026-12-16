package core

import (
	"os"
	"strings"
	"time"
)

// NewDraft creates the file in which a person writes what is to go to a record, such as "story 3". It is
// with the records of the project, so that a person has one folder to keep a copy of, and no write takes
// it: only who created it removes it.
func (w Workspace) NewDraft(project, record, extension string) (*os.File, error) {
	// The end is a number that no other draft has.
	pattern := project + "-" + strings.ReplaceAll(record, " ", "-") + "-" + time.Now().Format("20060102-150405") + "-*" + extension
	return w.storeOf(project).NewDraft(pattern)
}
