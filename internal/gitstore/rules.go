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
	// What earlier releases of xp wrote, which nobody wrote either.
	earlier []string
}

var (
	//go:embed records.gitignore
	defaultRules string
	//go:embed records.pre-commit-config.yaml
	defaultHooks string
	// As every release up to 0.11.0 wrote it.
	//go:embed records.pre-commit-config.0.11.0.yaml
	hooksOf0110 string
	// As 0.12.0 and 0.13.0 wrote it.
	//go:embed records.pre-commit-config.0.13.0.yaml
	hooksOf0130 string
	// As every release from 0.14.0 to 0.22.0 wrote it.
	//go:embed records.pre-commit-config.0.22.0.yaml
	hooksOf0220 string
	// As every release from 0.23.0 to 0.25.0 wrote it.
	//go:embed records.pre-commit-config.0.25.0.yaml
	hooksOf0250 string
	//go:embed records.markdownlint.yaml
	defaultMarkdown string
)

const (
	hooksFile    = ".pre-commit-config.yaml"
	markdownFile = ".markdownlint.yaml"
)

// RootFiles are the names of what Prepare completes.
func RootFiles() []string {
	var names []string
	for _, file := range rootFiles {
		names = append(names, file.name)
	}
	return names
}

var rootFiles = []rootFile{
	{".gitignore", defaultRules, "The .gitignore of the records: secrets and generated files stay out", true, nil},
	{hooksFile, defaultHooks, "The hooks of the records: no secret goes in, and the markdown is corrected", false, []string{hooksOf0110, hooksOf0130, hooksOf0220, hooksOf0250}},
	{markdownFile, defaultMarkdown, "The rules of the markdown of the records", false, nil},
}

// isDefault tells what nobody wrote.
func isDefault(name string, text []byte) bool {
	return slices.ContainsFunc(rootFiles, func(file rootFile) bool { return file.name == name && file.text == string(text) })
}

// isEarlierDefault tells what an earlier release of xp wrote.
func isEarlierDefault(name string, text []byte) bool {
	return slices.ContainsFunc(rootFiles, func(file rootFile) bool { return file.name == name && slices.Contains(file.earlier, string(text)) })
}

// HasEarlierDefault answers whether a file at the root is still as an earlier release of xp wrote it, so that the next
// write, or Prepare, writes the default of this release over it.
func (s Store) HasEarlierDefault() bool {
	return slices.ContainsFunc(rootFiles, func(file rootFile) bool {
		there, err := s.unlocked().look(file.name)
		return err == nil && there.isEarlierDefault(file.name)
	})
}

func (c content) isEarlierDefault(name string) bool {
	return strings.HasPrefix(c.mode, "100") && isEarlierDefault(name, c.text)
}

// bringUpToDate writes the default over what an earlier release of xp wrote, which nobody changed since, and answers
// the names of those files. Where the person accepted the hooks, they are asked again, as for any other change of
// these files.
func (w writer) bringUpToDate() (brought []string, err error) {
	w = w.whole()
	for _, file := range rootFiles {
		there, err := w.look(file.name)
		if err != nil {
			return brought, err
		}
		if there.isEarlierDefault(file.name) {
			if err := w.put(file.name, there, content{mode: there.mode, text: []byte(file.text)}); err != nil {
				return brought, err
			}
			brought = append(brought, file.name)
		}
	}
	return brought, nil
}

// writeRoot never writes over what is in the folder: only where there is nothing the default is written.
func (w writer) writeRoot(asked bool) (written []string, err error) {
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
	return written, nil
}

// commitRoot goes before anything else is committed, because what was changed by hand may have a secret in it.
// What is in the folder is committed as it is.
func (w writer) commitRoot() error {
	w = w.whole()
	if err := w.commitRootTakenOut(); err != nil {
		return err
	}
	if _, err := w.writeRoot(false); err != nil {
		return err
	}
	changed, err := w.changedAtRoot()
	if err != nil {
		return err
	}
	for _, file := range rootFiles {
		if slices.ContainsFunc(changed, func(entry uncommitted) bool { return entry.file == file.name }) {
			if err := w.commitRootFile(file); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w writer) commitRootFile(file rootFile) error {
	there, err := w.look(file.name)
	if err != nil {
		return err
	}
	paths := []string{file.name}
	seen := map[string]content{file.name: there}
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
			if seen, err = w.checkByHand(paths, "HEAD"); err != nil {
				return err
			}
		}
	}
	taker, done, err := w.taking(seen)
	if err != nil {
		return err
	}
	defer done()
	if there.mode != "" {
		if err := taker.runOn(paths, "add", "--force"); err != nil {
			return err
		}
	}
	return taker.commit(paths, message)
}

// The rules may ignore themselves, and what they keep out still has to stay out when others arrive. The other files,
// when the person ignores them, are only of this host.
func (w writer) changedAtRoot() ([]uncommitted, error) {
	changed, err := w.seenIn(RootFiles()...)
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
	removed, err := w.removedFromIndex(RootFiles()...)
	if err != nil || len(removed) == 0 {
		return err
	}
	ignored, err := w.ignoredAtRoot()
	if err != nil {
		return err
	}
	out := slices.DeleteFunc(removed, func(file string) bool { return !slices.Contains(ignored, file) })
	return w.takeOut(out, "The "+strings.Join(out, " and the ")+" of the records taken out by hand")
}

func (s Store) Exists() bool {
	_, err := os.Stat(s.git("HEAD"))
	return err == nil
}

// Prepared are the files that Prepare wrote, those that it brought up to date from what an earlier release of xp
// wrote, and those that the person ignores, which go to no other host.
type Prepared struct{ Written, UpToDate, Ignored []string }

// Prepare completes the repository with what is missing, because a person asked for it. It leaves nothing to tell
// about the creation.
func (s Store) Prepare() (done Prepared, err error) {
	err = s.locked(func(w writer) error {
		w = w.whole()
		if err := w.open(); err != nil {
			return err
		}
		if err := w.refuseLaterModel(); err != nil {
			return err
		}
		// They are written before the person is asked, who then answers once. What a try that is done again wrote counts too.
		brought, err := w.bringUpToDate()
		done.UpToDate = append(done.UpToDate, brought...)
		if err != nil {
			return err
		}
		now, err := w.writeRoot(true)
		done.Written = append(done.Written, now...)
		if err != nil {
			return err
		}
		if done.Ignored, err = w.ignoredAtRoot(); err != nil {
			return err
		}
		// An open merge is concluded only after the person answers, so they have to be able to.
		if err := w.RefuseOtherHooks(); err != nil {
			return err
		}
		if err := w.refuseUnfinishedWork(); err != nil {
			return err
		}
		return w.commitRoot()
	})
	if err != nil {
		return done, err
	}
	return done, s.Told(Notices{Created: true})
}
