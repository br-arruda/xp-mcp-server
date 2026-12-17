package gitstore

import _ "embed"

// rulesFile is at the root of the repository, so it is of no project.
const rulesFile = ".gitignore"

//go:embed records.gitignore
var defaultRules string

// writeRules goes before anything is committed, because what was changed by hand may have a secret in it. Of a
// command that was killed before its commit, the next one finds the file as it was written.
func (w writer) writeRules() error {
	w = w.whole()
	rules := content{mode: "100644", text: []byte(defaultRules)}
	there, err := w.look(rulesFile)
	if err != nil {
		return err
	}
	if there.mode == "" {
		if err := w.put(rulesFile, there, rules); err != nil {
			return err
		}
	} else if !there.is(rules) {
		return nil
	}
	changed, err := w.status("--", rulesFile)
	if err != nil || len(changed) == 0 {
		return err
	}
	paths := []string{rulesFile}
	if err := w.runOn(paths, "add"); err != nil {
		return err
	}
	return w.commit(paths, "The .gitignore of the records: secrets and generated files stay out")
}
