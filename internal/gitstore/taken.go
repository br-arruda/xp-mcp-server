package gitstore

import (
	"bytes"
	"errors"
	"os"
	"path"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
)

// textsAsCommitted answers what is in the folder of the files, given as git ls-files --stage tells of them, and only
// while it is what git has: a save of a moment ago would go along with a move, and no hook saw it. What is in the
// folder may not be what git holds, as with the ends of the lines or another encoding, so git compares them.
func (w writer) textsAsCommitted(tracked []string) (map[string]content, error) {
	if !w.checks {
		return nil, nil
	}
	texts, files := map[string]content{}, map[string]content{}
	var names, objects, others, held []string
	for _, entry := range tracked {
		about, file, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(about)
		if fields[0] == submodule {
			texts[file] = content{mode: submodule}
			continue
		}
		there, err := w.look(file)
		if err != nil {
			return nil, err
		}
		if !there.isFile() {
			return nil, errChangedMeanwhile
		}
		texts[file] = there
		if there.mode == link {
			// Git would follow it, and converts nothing of where it leads.
			others, held = append(others, file), append(held, fields[1])
			continue
		}
		files[w.fromRoot(file)] = there
		names, objects = append(names, file), append(objects, fields[1])
	}
	now, err := w.objectsOf(names, files)
	if err != nil {
		return nil, err
	}
	for n, object := range now {
		if object != objects[n] {
			others, held = append(others, names[n]), append(held, objects[n])
		}
	}
	if len(others) == 0 {
		return texts, nil
	}
	// Git leaves alone what was committed before the attributes that would convert it.
	asHeld, err := w.contents(held)
	if err != nil {
		return nil, err
	}
	for n, file := range others {
		if !bytes.Equal(texts[file].text, asHeld[n]) {
			return nil, errChangedMeanwhile
		}
	}
	return texts, nil
}

// objectsOf answers what git would hold of each file with these texts, where it is.
func (w writer) objectsOf(names []string, files map[string]content) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	taker, done, err := w.taking(files)
	if err != nil {
		return nil, err
	}
	defer done()
	var asked strings.Builder
	for _, file := range names {
		asked.WriteString(`"` + quoted.Replace(w.fromRoot(file)) + "\"\n")
	}
	answer, err := taker.whole().run([]byte(asked.String()), "hash-object", "--stdin-paths")
	return strings.Fields(answer), err
}

// A name in quotes may have any letter.
var quoted = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

const commitFolder = "xp-commit"

// taking answers the writer whose commits have these very texts of the files, named from the root, which are what the
// hooks saw. Git reads a file by itself when it adds and commits it, and a person may save it right before that, so it
// reads them in a folder apart, where nobody saves. A file with no mode is gone.
func (w writer) taking(files map[string]content) (taker writer, done func(), err error) {
	nothing := func() {}
	if !w.checks {
		return w, nothing, nil
	}
	for _, c := range files {
		// Git asks the repository in the folder for its commit.
		if c.mode == submodule {
			return w, nothing, nil
		}
	}
	apart := w
	apart.root, apart.folder = w.git(commitFolder), ""
	// What stays there when it cannot be removed is what the hooks let through, and the next commit removes it.
	done = func() { _ = os.RemoveAll(apart.root) }
	defer func() {
		if err != nil {
			done()
		}
	}()
	// Git is started in the folder of the records.
	if err := errors.Join(inuse.RemoveAll(apart.root), inuse.Refused(apart.root, os.MkdirAll(apart.Path(w.folder), 0o700))); err != nil {
		return w, nothing, err
	}
	for file, c := range files {
		if err := apart.lay(file, c); err != nil {
			return w, done, err
		}
		if err := w.layAttributes(apart, file, files); err != nil {
			return w, done, err
		}
	}
	w.takesFrom = apart.root
	return w, done, nil
}

func (w writer) lay(file string, c content) error {
	if !c.isFile() {
		return nil
	}
	target := w.Path(file)
	if err := errors.Join(os.MkdirAll(w.Path(path.Dir(file)), 0o700), w.create(target, target, c)); err != nil || c.mode == link {
		return inuse.Refused(target, err)
	}
	// The index keeps the time, and by one that no file in the records has git compares what is there with what it took.
	return os.Chtimes(target, time.Unix(1, 0), time.Unix(1, 0))
}

// Git obeys the attributes that are in the folders above a file also when they are in no commit.
func (w writer) layAttributes(apart writer, file string, files map[string]content) error {
	for folder := path.Dir(file); ; folder = path.Dir(folder) {
		attributes := path.Join(folder, ".gitattributes")
		if _, isTaken := files[attributes]; !isTaken {
			there, err := w.whole().look(attributes)
			if err != nil {
				return err
			}
			if strings.HasPrefix(there.mode, "100") {
				if err := apart.lay(attributes, there); err != nil {
					return err
				}
			}
		}
		if folder == "." {
			return nil
		}
	}
}
