package gitstore

import (
	_ "embed"
	"strings"
)

// rulesFile is at the root of the repository, so it is of no project.
const rulesFile = ".gitignore"

//go:embed records.gitignore
var defaultRules string

// commitRules goes before anything else is committed, because what was changed by hand may have a secret in it.
// What is in the folder is committed as it is; only where there is nothing the default is written.
func (w writer) commitRules() error {
	w = w.whole()
	there, err := w.look(rulesFile)
	if err != nil {
		return err
	}
	if there.mode == "" {
		there = content{mode: "100644", text: []byte(defaultRules)}
		if err := w.put(rulesFile, content{}, there); err != nil {
			return err
		}
	}
	// Git reads no rules from a link or from a folder.
	if !strings.HasPrefix(there.mode, "100") {
		return nil
	}
	changed, err := w.changedRules()
	if err != nil || len(changed) == 0 {
		return err
	}
	paths := []string{rulesFile}
	if err := w.runOn(paths, "add", "--force"); err != nil {
		return err
	}
	message := "The .gitignore of the records: secrets and generated files stay out"
	if string(there.text) != defaultRules {
		message = "The .gitignore of the records changed by hand"
	}
	return w.commit(paths, message)
}

// The file may ignore itself, and what it keeps out still has to stay out when another one arrives.
func (w writer) changedRules() ([]uncommitted, error) {
	return w.status("--ignored", "--", rulesFile)
}
