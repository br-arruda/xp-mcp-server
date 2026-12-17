package gitstore

import (
	_ "embed"
	"os"
	"slices"
	"strings"
)

// rootFile is one that xp writes at the root of the repository, so it is of no project.
type rootFile struct {
	name, text, message string
	// The others are written only when a person asks for them.
	comesBack bool
}

var (
	//go:embed records.gitignore
	defaultRules string
	//go:embed records.pre-commit-config.yaml
	defaultHooks string
	//go:embed records.markdownlint.yaml
	defaultMarkdown string
)

const hooksFile = ".pre-commit-config.yaml"

// RootFiles are the names of what Prepare completes.
func RootFiles() []string {
	var names []string
	for _, file := range rootFiles {
		names = append(names, file.name)
	}
	return names
}

var rootFiles = []rootFile{
	{".gitignore", defaultRules, "The .gitignore of the records: secrets and generated files stay out", true},
	{hooksFile, defaultHooks, "The hooks of the records: no secret goes in, and the markdown is corrected", false},
	{".markdownlint.yaml", defaultMarkdown, "The rules of the markdown of the records", false},
}

// isDefault tells what nobody wrote.
func isDefault(name string, text []byte) bool {
	return slices.ContainsFunc(rootFiles, func(file rootFile) bool { return file.name == name && file.text == string(text) })
}

// commitRoot goes before anything else is committed, because what was changed by hand may have a secret in it.
// What is in the folder is committed as it is; only where there is nothing the default is written.
func (w writer) commitRoot(asked bool) (written []string, err error) {
	w = w.whole()
	if err := w.commitRootTakenOut(); err != nil {
		return nil, err
	}
	for _, file := range rootFiles {
		there, err := w.look(file.name)
		if err != nil {
			return written, err
		}
		if there.mode != "" || !asked && !file.comesBack {
			continue
		}
		if err := w.put(file.name, content{}, content{mode: "100644", text: []byte(file.text)}); err != nil {
			return written, err
		}
		written = append(written, file.name)
	}
	changed, err := w.changedAtRoot()
	if err != nil {
		return written, err
	}
	for _, file := range rootFiles {
		if slices.ContainsFunc(changed, func(entry uncommitted) bool { return entry.file == file.name }) {
			if err := w.commitRootFile(file); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

func (w writer) commitRootFile(file rootFile) error {
	there, err := w.look(file.name)
	if err != nil {
		return err
	}
	paths := []string{file.name}
	message := file.message
	if string(there.text) != file.text {
		message = "The " + file.name + " of the records changed by hand"
	}
	// Git cannot add what is in neither the index nor the folder, and needs not to, to commit that it is gone.
	if there.mode != "" {
		// Git reads no rules from a link or from a folder.
		if !strings.HasPrefix(there.mode, "100") {
			return nil
		}
		// The default is not of a person, and has to go in before the hooks can run.
		if message != file.message {
			if err := w.checkByHand(paths, "HEAD"); err != nil {
				return err
			}
		}
		if err := w.runOn(paths, "add", "--force"); err != nil {
			return err
		}
	}
	return w.commit(paths, message)
}

// The rules may ignore themselves, and what they keep out still has to stay out when others arrive. The other files,
// when the person ignores them, are only of this host.
func (w writer) changedAtRoot() ([]uncommitted, error) {
	changed, err := w.status(append([]string{"--ignored", "--"}, RootFiles()...)...)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	ignored, err := w.ignoredAtRoot()
	return slices.DeleteFunc(changed, func(entry uncommitted) bool { return slices.Contains(ignored, entry.file) }), err
}

func (w writer) ignoredAtRoot() ([]string, error) {
	var names []string
	for _, file := range rootFiles {
		if !file.comesBack {
			names = append(names, file.name)
		}
	}
	return w.ignoredIn(w.root, w.there(names))
}

func (w writer) commitRootTakenOut() error {
	answer, err := w.run(nil, append([]string{"diff", "--cached", "--name-only", "--diff-filter=D", "--no-renames", "-z", "--"}, RootFiles()...)...)
	if err != nil || answer == "" {
		return err
	}
	ignored, err := w.ignoredAtRoot()
	if err != nil {
		return err
	}
	out := slices.DeleteFunc(split(answer), func(file string) bool { return !slices.Contains(ignored, file) })
	return w.takeOut(out, "The "+strings.Join(out, " and the ")+" of the records taken out by hand")
}

func (s Store) Exists() bool {
	_, err := os.Stat(s.git("HEAD"))
	return err == nil
}

// Prepared are the files that Prepare wrote, and those that the person ignores, which go to no other host.
type Prepared struct{ Written, Ignored []string }

// Prepare completes the repository with what is missing, because a person asked for it. It leaves nothing to tell
// about the creation.
func (s Store) Prepare() (done Prepared, err error) {
	err = s.locked(func(w writer) error {
		w = w.whole()
		if err := w.open(); err != nil {
			return err
		}
		// An open merge is concluded only after the person answers, so they have to be able to.
		if err := w.RefuseOtherHooks(); err != nil {
			return err
		}
		if err := w.refuseUnfinishedWork(); err != nil {
			return err
		}
		// What a try that is done again wrote was written too.
		now, err := w.commitRoot(true)
		done.Written = append(done.Written, now...)
		if err == nil {
			done.Ignored, err = w.ignoredAtRoot()
		}
		return err
	})
	if err != nil {
		return done, err
	}
	return done, s.Told(Notices{Created: true})
}
