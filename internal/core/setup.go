package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/handover"
	"github.com/br-arruda/xp-mcp-server/internal/userhome"
)

// Setup is what was done to the repository of the records, what was already there, and what is left for the person.
type Setup struct {
	Folder  string   `json:"folder,omitempty"`
	Done    []string `json:"done,omitempty"`
	InPlace []string `json:"in_place,omitempty"`
	Left    []string `json:"left,omitempty"`
	// ForThePerson is what xp never does by itself, as registering its server in an assistant.
	ForThePerson []handover.Step `json:"for_the_person,omitempty"`

	workspace Workspace
	place     config.Place
	store     gitstore.Store
	shown     gitstore.Shown
	// The files wait for the answer of the person about hooks that are others now.
	waits   bool
	written []string
}

const hooksOnThisMachine = "the hooks on this machine"

// SetUp creates the repository of the records when there is none, and completes it with the files that are missing.
// The hooks wait for the answer of the person.
func (w Workspace) SetUp(label string) (Setup, error) {
	if w.repository == (Repository{}) {
		return Setup{}, errNotOpened
	}
	// To look for the project may bring the records of another host, and so create the repository.
	places, existed := w.config.AllOf(w.name()), map[string]bool{}
	for _, place := range places {
		existed[place.Folder] = w.storeIn(place).Exists()
	}
	if label != "" || len(places) > 1 {
		var err error
		if label, err = w.chooseHere(label); err != nil {
			return Setup{}, err
		}
	}
	place := w.config.Of(w.name(), label)
	setup := Setup{Folder: place.Folder, workspace: w, place: place, store: w.storeIn(place)}
	// What is changed by hand goes through the hooks, so they come first when there are files that say which.
	downloaded, err := setup.downloadHooks()
	if err != nil {
		return Setup{}, err
	}
	if repository := "the repository of the records in " + place.Folder; existed[place.Folder] {
		setup.InPlace = append(setup.InPlace, repository)
	} else {
		setup.Done = append(setup.Done, "Created "+repository)
	}
	// Another host may have the files already.
	w.keep(place, setup.store.ExchangeNow())
	if err := setup.complete(); err != nil {
		return Setup{}, err
	}
	if !downloaded {
		_, err = setup.downloadHooks()
	}
	return setup, err
}

// complete writes the files that are missing and commits what was changed by hand in the others, unless the hooks that
// look at it wait for the person.
func (s *Setup) complete() error {
	prepared, err := s.store.Prepare()
	if _, s.waits = errors.AsType[gitstore.OtherHooks](err); err != nil && !s.waits {
		return refusedForModel(err)
	}
	said := func(file string) string {
		if slices.Contains(prepared.Ignored, file) {
			return file + ", which git ignores, so it stays only on this machine"
		}
		return file
	}
	for _, file := range prepared.Written {
		s.written = append(s.written, file)
		s.Done = append(s.Done, "Wrote "+said(file))
	}
	for _, file := range prepared.UpToDate {
		s.written = append(s.written, file)
		s.Done = append(s.Done, "Brought up to date what an earlier release of xp wrote: "+said(file))
	}
	if s.waits {
		return nil
	}
	for _, file := range gitstore.RootFiles() {
		if !slices.Contains(s.written, file) {
			s.InPlace = append(s.InPlace, said(file))
		}
	}
	if len(prepared.Written)+len(prepared.UpToDate) > 0 {
		s.workspace.exchange(s.place)
	}
	return nil
}

// answered goes on with what waited for the answer.
func (s *Setup) answered(accepted bool, done string) error {
	home, err := userhome.Folder()
	if err != nil {
		return err
	}
	if err := config.KeepHooks(home, s.Folder, accepted); err != nil {
		return err
	}
	s.Done = append(s.Done, done+" "+hooksOnThisMachine)
	s.workspace.config.Answer(s.Folder, accepted)
	s.store = s.workspace.storeIn(s.place)
	if !s.waits {
		return nil
	}
	if err := s.complete(); err != nil {
		return err
	}
	s.workspace.keep(s.place, s.store.ExchangeNow())
	return nil
}

func (s Setup) wereAccepted() bool {
	accepted, _ := s.workspace.config.AnswerAbout(s.Folder)
	return accepted
}

// downloadHooks brings what an accepted configuration has come to need, as with another version of a hook. It brings
// nothing for what an earlier release of xp wrote: that is about to be brought up to date, and the person asked again,
// and the hooks of that release may be ones that cannot be installed any more.
func (s Setup) downloadHooks() (done bool, err error) {
	if !s.wereAccepted() || s.workspace.withoutHooks || !s.store.HasHooksFile() || s.store.HasEarlierDefault() || s.store.RefuseOtherHooks() != nil {
		return false, nil
	}
	if err := s.store.DownloadHooks(); err != nil {
		return false, fmt.Errorf(`the hooks that the person accepted cannot run: %w
try again; or, when it is their configuration that cannot be installed, correct it in %s, and run xp setup --only hooks, which shows the change and asks about it; or, to write without them from now on, only with the yes of the person: xp setup --only hooks --decline-hooks`,
			err, s.store.HooksFile())
	}
	return true, nil
}

// AboutTheHooks is what the person is told before they answer.
func (s *Setup) AboutTheHooks() (string, error) {
	var err error
	if s.shown, err = s.store.ShowHooks(); err != nil {
		return "", err
	}
	if s.HaveOthers() && s.shown.Changes != "" {
		return fmt.Sprintf(`The files at the root of the records in %s that the hooks run with are not the ones that you accepted on this machine:
they came to be others by a sync, by hand or by a release of xp that brought them up to date. xp runs no hook and writes
nothing until you answer. With a yes, pre-commit downloads what the hooks need, and their commands run here with these
files, at each write of xp and at each commit of yours. With a no, xp writes with no hooks. What changed, with - before what is gone and + before what is new:
%s`, s.Folder, s.shown.Changes), nil
	}
	about := fmt.Sprintf(`The hooks look at what is committed to the records in %s on this machine, by you and by xp. As xp writes them, they refuse
a secret, a private key, a new file of more than 500 KB, a name that Windows cannot have and, in a merge, the marks of a
conflict, and correct the markdown: xp commits the correction with the write, and a commit of yours stops, for you to add
it. What they refuse, xp does not write.
To install them, pre-commit downloads gitleaks, pre-commit-hooks and markdownlint-cli2 from GitHub, with the packages of Go,
Python and Node that they need, about 600 MB, to its cache. From then on each write takes about a second longer, or two when
the markdown is corrected.`, s.Folder)
	if s.shown.Changes != "" {
		about += "\nThe files at the root of the records that the hooks run with are not as xp writes them, and the commands in them run here too. " +
			"What is different, with - before what is gone and + before what is new:\n" + s.shown.Changes
	} else if s.wereAccepted() && !s.HaveOthers() {
		about = "You accepted the hooks of the records on this machine, but git does not run them in your own commits: its hook there is gone, or is another one. What xp writes is still checked.\n" + about
	}
	return about, nil
}

// HaveOthers answers whether the person accepted hooks, and not the ones that are there now.
func (s Setup) HaveOthers() bool { return s.wereAccepted() && s.store.RefuseOtherHooks() != nil }

// AreKnown answers whether what the person was told now had been told before, so that a yes may be to it.
func (s Setup) AreKnown() bool { return s.shown.IsKnown }

// HasHooks answers whether the person accepted the hooks and git runs them.
func (s *Setup) HasHooks() (bool, error) {
	if !s.wereAccepted() || s.HaveOthers() || !s.store.HasHooks() {
		return false, nil
	}
	isBlind, err := s.tellOfColors()
	if !isBlind && err == nil {
		s.InPlace = append(s.InPlace, hooksOnThisMachine)
	}
	return true, err
}

func (s *Setup) tellOfColors() (bool, error) {
	name, setting, err := s.store.AlwaysColored()
	if err != nil || setting == "" {
		return false, err
	}
	s.Left = append(s.Left, "the hooks find no secret in your own commits, because git gives gitleaks the changes with colors: "+setting+
		"; change it, as with git config --global "+name+" auto when it is of all your repositories. What xp writes is checked without it")
	return true, nil
}

// WhyNoHooks says what keeps the hooks from being installed, or nothing.
func (s Setup) WhyNoHooks() (string, error) {
	elsewhere, err := s.store.HooksElsewhere()
	if err != nil || elsewhere == "" {
		return "", err
	}
	why := "git would not run the hooks of the records, because a setting gives another folder for all hooks: " + elsewhere
	if s.wereAccepted() {
		why += "; your own commits are not looked at, while xp goes on checking what it writes"
	}
	return why + "; take it out, as with git config --global --unset core.hooksPath when it is of all your repositories", nil
}

// AcceptHooks keeps the answer only when the hooks are installed, so that it is never of what does not run.
func (s *Setup) AcceptHooks() error {
	if err := s.store.AcceptHooks(s.shown); err != nil {
		return fmt.Errorf("the hooks were not installed: %w", err)
	}
	if err := s.answered(true, "Installed"); err != nil {
		return err
	}
	if why, err := s.WhyNoHooks(); err != nil || why != "" {
		s.Left = append(s.Left, why)
		return err
	}
	_, err := s.tellOfColors()
	return err
}

func (s *Setup) DeclineHooks() error {
	if err := s.answered(false, "Declined"); err != nil {
		return err
	}
	if s.store.HasHooks() {
		s.Left = append(s.Left, "the hook of git that is already there still looks at your own commits; take it out with: pre-commit uninstall, in "+s.Folder)
	}
	return nil
}

// SetupNotices tell of each repository of records that was created, unless the person already answered about it.
func (w Workspace) SetupNotices() []string {
	if w.exchanges == nil {
		return nil
	}
	var notices []string
	for _, place := range w.exchanges.places {
		untold, _ := w.storeIn(place).Untold()
		given := w.exchanges.given[place]
		given.Created = untold.Created
		w.exchanges.given[place] = given
		if _, answered := w.config.AnswerAbout(place.Folder); untold.Created && !answered {
			notices = append(notices, setupNotice(place.Folder))
		}
	}
	return notices
}

func setupNotice(folder string) string {
	return fmt.Sprintf("the repository of the records was created in %s; to have it look for secrets and correct the markdown, "+
		"run xp setup, which asks the person before it installs anything", folder)
}
