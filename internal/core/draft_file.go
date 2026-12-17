package core

import (
	"strings"
	"time"
)

// NewDraft creates the file in which a person writes what is to go to a record, such as "story 3". It is
// with the records of the project, so that a person has one folder to keep a copy of, and no write takes
// it: only who created it removes it.
func (w Workspace) NewDraft(project, record string) (path string, err error) {
	return w.storeOf(project).NewDraft(nameOfDraft(project, record) + ".md")
}

// NewDraftFolder creates the folder in which a person changes many records, as NewDraft does a file.
func (w Workspace) NewDraftFolder(project, records string) (path string, err error) {
	return w.storeOf(project).NewDraftFolder(nameOfDraft(project, records))
}

// The end is a number that no other draft has.
func nameOfDraft(project, record string) string {
	return project + "-" + strings.ReplaceAll(record, " ", "-") + "-" + time.Now().Format("20060102-150405") + "-*"
}
