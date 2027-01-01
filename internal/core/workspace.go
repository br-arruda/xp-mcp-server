package core

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type Workspace struct {
	organization string
	// The command, the call or the variable says the organization.
	isNamed    bool
	repository Repository
	outside    error
	// Where git is asked about the repository of the code.
	workingDir string
	byDefault  folderDefault
	session    *Session
	config     config.Config
	exchanges  *exchanges
	asItIsHere bool
	// The person is turning the hooks off.
	withoutHooks bool
	// The command, or the tool of the server, that who waits for its write is told of.
	command string
}

var errNotOpened = errors.New("the workspace was not opened with OpenWorkspace")

func OpenWorkspace(workingDir, organization string) (Workspace, error) {
	// What the person confirmed comes first, because the git that finds the repository is one of those programs.
	if _, err := readConfig(); err != nil {
		return Workspace{}, err
	}
	w := Workspace{workingDir: workingDir}
	found, err := findCheckout(workingDir)
	if _, isOutside := errors.AsType[NoRepository](err); isOutside {
		w.outside = err
	} else if err != nil {
		return Workspace{}, err
	} else {
		w.repository, w.byDefault = found.repository, readDefault(found)
	}
	return w.Again(organization)
}

// Again opens the same workspace: it reads the configuration as it is now, so who holds it for long calls this
// before each use, and never writes where the records are no more. Who changes the default of the folder meanwhile must
// not take another to another project in silence, so it is not read again.
func (w Workspace) Again(organization string) (Workspace, error) {
	read, err := readConfig()
	if err != nil {
		return Workspace{}, err
	}
	if err := read.RefuseRecordsOfBefore(); err != nil {
		return Workspace{}, err
	}
	// Every command is told what there is to say about git, also one that finds all it needs without it.
	if err := program.Find("git").Err(); err != nil {
		return Workspace{}, gitstore.Explain(err)
	}
	again := Workspace{
		repository: w.repository, outside: w.outside, workingDir: w.workingDir, byDefault: w.byDefault, session: w.session, config: read, command: w.command,
		exchanges: &exchanges{}, isNamed: namedOrganization(organization) != "",
	}
	again.organization, err = again.findOrganization(organization)
	return again, err
}

func (w Workspace) name() string { return w.repository.Organization + "/" + w.repository.Name }

func (w Workspace) hasIdentity() bool { return w.repository != Repository{} }

func (w Workspace) whyNoIdentity() string {
	if w.outside != nil {
		return w.outside.Error()
	}
	return fmt.Sprintf(`the git repository at %s has no remote named "origin"`, w.byDefault.folder)
}

func (w Workspace) place() config.Place { return w.config.Of(w.organization) }

func (w Workspace) store() gitstore.Store {
	place := w.place()
	accepted, _ := w.config.AnswerAbout(place.Folder)
	return gitstore.New(place.Folder, records.ProjectsFolder, place.Remote).WithHooks(accepted && !w.withoutHooks).Doing(w.command).OfRelease(release)
}

// toRead answers the store for a command that only reads, which another that writes does not keep waiting.
// Who reads to write waits as a write does, so that it does not write from what the other is changing.
func (w Workspace) toRead() gitstore.Store {
	if w.asItIsHere {
		return w.store()
	}
	return w.store().Briefly(&w.exchanges.met)
}

func (w Workspace) pathOf(record string) string { return w.store().Path(record) }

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

func (w Workspace) read(label string, read func(records.Project, fs.FS) error) error {
	if w.organization == "" {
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
	w.exchanges.isLookedAt = true
	return w.toRead().Read(func(tree fs.FS) error {
		project, err := records.Read(tree, chosen)
		if err != nil {
			return err
		}
		return read(project, tree)
	})
}

func (w Workspace) write(label string, names named, plan func(*draft) error, answer func(records.Project, newNumbers) error) error {
	if w.organization == "" {
		return errNotOpened
	}
	chosen, err := w.AsItIsHere().chooseHere(label)
	if err != nil {
		return err
	}
	if err := w.refuseIfRenumbered(); err != nil {
		return err
	}
	if err := w.store().Write(chosen, func(tree fs.FS) (gitstore.Change, error) {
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
		d.change.Model = records.ModelMark{Version: records.LastModel, Release: release}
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
	w.exchanges.wroteIn = chosen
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
	if problem.IsMissing && w.store().IsMerging() {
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
