package core

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Workspace struct {
	repository Repository
	// Where git is asked about the repository of the code.
	workingDir string
	config     config.Config
	exchanges  *exchanges
	asItIsHere bool
	// The person is turning the hooks off.
	withoutHooks bool
	// The command, or the tool of the server, that who waits for its write is told of.
	command string
}

var errNotOpened = errors.New("the workspace was not opened with OpenWorkspace")

func OpenWorkspace(workingDir string) (Workspace, error) {
	// What the person confirmed comes first, because the git that finds the repository is one of those programs.
	if _, err := readConfig(); err != nil {
		return Workspace{}, err
	}
	repository, err := FindRepository(workingDir)
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{repository: repository, workingDir: workingDir}.Again()
}

// Again opens the same workspace: it reads the configuration as it is now, so who holds it for long calls this
// before each use, and never writes where the records are no more.
func (w Workspace) Again() (Workspace, error) {
	read, err := readConfig()
	if err != nil {
		return Workspace{}, err
	}
	// Every command is told what there is to say about git, also one that finds all it needs without it.
	if err := program.Find("git").Err(); err != nil {
		return Workspace{}, gitstore.Explain(err)
	}
	return Workspace{
		repository: w.repository, workingDir: w.workingDir, config: read, command: w.command,
		exchanges: &exchanges{last: map[config.Place]gitstore.Outcome{}, given: map[config.Place]gitstore.Notices{}},
	}, nil
}

func (w Workspace) name() string { return w.repository.Organization + "/" + w.repository.Name }

func (w Workspace) storeIn(place config.Place) gitstore.Store {
	accepted, _ := w.config.AnswerAbout(place.Folder)
	return gitstore.New(place.Folder, w.name(), place.Remote).WithHooks(accepted && !w.withoutHooks).Doing(w.command).OfRelease(release)
}

// toRead answers the store of a place for a command that only reads, which another that writes does not keep waiting.
// Who reads to write waits as a write does, so that it does not write from what the other is changing.
func (w Workspace) toRead(place config.Place) gitstore.Store {
	if w.asItIsHere {
		return w.storeIn(place)
	}
	return w.storeIn(place).Briefly(&w.exchanges.met)
}

func (w Workspace) storeOf(label string) gitstore.Store {
	return w.storeIn(w.config.Of(w.name(), label))
}

// The path of a record starts with the label of its project.
func (w Workspace) pathOf(record string) string {
	label, _, _ := strings.Cut(record, "/")
	return w.storeOf(label).Path(record)
}

func (w Workspace) identity() string {
	return w.repository.Host + "/" + w.name()
}

// AsItIsHere answers the workspace for who reads only to write: with what is new on the remote brought by
// that reading, the write would be taken for one made after it, and would go over it in silence. The
// exchange that follows the write joins the two.
func (w Workspace) AsItIsHere() Workspace {
	w.asItIsHere = true
	return w
}

// Doing answers the workspace for the command, or the tool of the server, of that name.
func (w Workspace) Doing(command string) Workspace {
	w.command = command
	return w
}

// WithoutHooks answers the workspace for who turns the hooks off, which has to work also when they cannot run.
func (w Workspace) WithoutHooks() Workspace {
	w.withoutHooks = true
	return w
}

// chooseHere does not wait for the network, except when the project is not here, as in the first use.
func (w Workspace) chooseHere(label string) (string, error) {
	chosen, err := w.chooseProject(label)
	if _, isHeld := errors.AsType[gitstore.Held](err); err != nil && !isHeld {
		return w.chooseRefreshed(label)
	}
	return chosen, err
}

func (w Workspace) chooseRefreshed(label string) (string, error) {
	places := w.placesOf(label)
	w.refresh(places)
	chosen, err := w.chooseProject(label)
	if _, none := errors.AsType[noProject](err); none && w.lookAgain(places) {
		return w.chooseProject(label)
	}
	return chosen, err
}

func (w Workspace) read(label string, read func(records.Project, fs.FS) error) error {
	if w.repository == (Repository{}) {
		return errNotOpened
	}
	choose := w.chooseRefreshed
	if w.asItIsHere {
		choose = w.chooseHere
	}
	chosen, err := choose(label)
	if err != nil {
		return err
	}
	place := w.config.Of(w.name(), chosen)
	w.tellOf(place)
	return w.toRead(place).Read(func(tree fs.FS) error {
		project, err := records.Read(tree, chosen)
		if err != nil {
			return err
		}
		return read(project, tree)
	})
}

func (w Workspace) write(label string, names named, plan func(*draft) error, answer func(records.Project, newNumbers) error) error {
	if w.repository == (Repository{}) {
		return errNotOpened
	}
	chosen, err := w.AsItIsHere().chooseHere(label)
	if err != nil {
		return err
	}
	if err := w.refuseIfRenumbered(); err != nil {
		return err
	}
	if err := w.storeOf(chosen).Write(chosen, func(tree fs.FS) (gitstore.Change, error) {
		// A join that was interrupted is finished by now, with what it has to tell.
		if err := w.refuseOldNumbers(chosen, names); err != nil {
			return gitstore.Change{}, err
		}
		project, err := records.Read(tree, chosen)
		if err != nil {
			return gitstore.Change{}, err
		}
		d := draft{project: project, tree: tree, workspace: w}
		if err := plan(&d); err != nil {
			return gitstore.Change{}, w.withWholePaths(err)
		}
		if err := d.refuseBrokenPlaces(); err != nil {
			return gitstore.Change{}, w.withWholePaths(err)
		}
		if err := d.themesToTags(); err != nil {
			return gitstore.Change{}, err
		}
		d.change.Model = modelOf(project, d.change)
		return d.change, nil
	}, func(tree fs.FS) error {
		project, err := records.Read(tree, chosen)
		if err != nil {
			return err
		}
		return answer(project, nil)
	}); err != nil {
		return refusedForModel(err)
	}
	return w.sendAnd(chosen, answer)
}

func (w Workspace) problems(found []records.Problem) []string {
	var texts []string
	for _, problem := range found {
		texts = append(texts, w.withWholePath(problem).Error())
	}
	return texts
}

// The path is whole, because who corrects the record opens its file.
func (w Workspace) withWholePath(problem records.Problem) records.Problem {
	label, _, _ := strings.Cut(problem.Path, "/")
	if problem.IsMissing && w.storeOf(label).IsMerging() {
		problem.Text = "a merge of the records is open, so conclude it with xp sync first; if this is still so then, " + problem.Text
	}
	problem.Path = w.pathOf(problem.Path)
	return problem
}

func (w Workspace) withWholePaths(err error) error {
	refused, corrects := errors.AsType[mustBeCorrected](err)
	if !corrects {
		return err
	}
	var whole mustBeCorrected
	for _, problem := range refused {
		whole = append(whole, w.withWholePath(problem))
	}
	return whole
}

// ReadingNotices say that what was read is what was last committed, because another xp was writing.
func (w Workspace) ReadingNotices() []string {
	if w.exchanges == nil {
		return nil
	}
	return w.exchanges.met.Notices()
}
