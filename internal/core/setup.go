package core

import (
	"fmt"
	"os"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
)

// Setup is what was done to the repository of the records, what was already there, and what is left for the person.
type Setup struct {
	Folder  string   `json:"folder"`
	Done    []string `json:"done,omitempty"`
	InPlace []string `json:"in_place,omitempty"`
	Left    []string `json:"left,omitempty"`

	store    gitstore.Store
	accepted bool
}

const hooksOnThisMachine = "the hooks on this machine"

// SetUp creates the repository of the records when there is none, and completes it with the files that are missing.
// The hooks wait for the answer of the person.
func (w Workspace) SetUp(label string) (Setup, error) {
	if w.repository == (Repository{}) {
		return Setup{}, errNotOpened
	}
	if label == "" && len(w.config.AllOf(w.name())) > 1 {
		chosen, err := w.chooseHere(label)
		if err != nil {
			return Setup{}, err
		}
		label = chosen
	}
	place := w.config.Of(w.name(), label)
	setup := Setup{Folder: place.Folder, store: w.storeIn(place), accepted: w.config.Hooks[place.Folder]}
	// What is changed by hand goes through the hooks, so they come first when there are files that say which.
	downloaded, err := w.downloadHooks(setup)
	if err != nil {
		return Setup{}, err
	}
	if repository := "the repository of the records in " + place.Folder; setup.store.Exists() {
		setup.InPlace = append(setup.InPlace, repository)
	} else {
		setup.Done = append(setup.Done, "Created "+repository)
	}
	// Another host may have the files already.
	w.keep(place, setup.store.ExchangeNow())
	written, err := setup.store.Prepare()
	if err != nil {
		return Setup{}, err
	}
	missing := map[string]bool{}
	for _, file := range written {
		missing[file] = true
		setup.Done = append(setup.Done, "Wrote "+file)
	}
	for _, file := range gitstore.RootFiles() {
		if !missing[file] {
			setup.InPlace = append(setup.InPlace, file)
		}
	}
	if len(written) > 0 {
		w.exchange(place)
	}
	if !downloaded {
		_, err = w.downloadHooks(setup)
	}
	return setup, err
}

// downloadHooks brings what an accepted configuration has come to need, as with another version of a hook.
func (w Workspace) downloadHooks(setup Setup) (done bool, err error) {
	if !setup.accepted || w.withoutHooks || !setup.store.HasHooksFile() {
		return false, nil
	}
	if err := setup.store.DownloadHooks(); err != nil {
		return false, fmt.Errorf("the hooks that the person accepted cannot run: %w\ntry again; or, to write without them from now on, only with the yes of the person: xp setup --decline-hooks", err)
	}
	return true, nil
}

// AboutTheHooks is what the person is told before they answer.
func (s Setup) AboutTheHooks() string {
	return fmt.Sprintf(`The hooks look at what is committed to the records in %s on this machine, by you and by xp. As xp writes them, they refuse
a secret, a private key, a new file of more than 500 KB and the marks of a conflict, and correct the markdown: xp commits the
correction with the write, and a commit of yours stops, for you to add it. What they refuse, xp does not write.
To install them, pre-commit downloads gitleaks, pre-commit-hooks and markdownlint-cli2 from GitHub, with the packages of Go,
Python and Node that they need, about 600 MB, to its cache. From then on each write takes about a second longer, or two when
the markdown is corrected.`, s.Folder)
}

// HasHooks answers whether the person accepted the hooks and they are installed.
func (s *Setup) HasHooks() bool {
	has := s.accepted && s.store.HasHooks()
	if has {
		s.InPlace = append(s.InPlace, hooksOnThisMachine)
	}
	return has
}

// AcceptHooks keeps the answer only when the hooks are installed, so that it is never of what does not run.
func (s *Setup) AcceptHooks() error {
	if err := s.store.InstallHooks(); err != nil {
		return fmt.Errorf("the hooks were not installed: %w", err)
	}
	if err := config.KeepHooks(os.Getenv("HOME"), s.Folder, true); err != nil {
		return err
	}
	s.Done = append(s.Done, "Installed "+hooksOnThisMachine)
	return nil
}

func (s *Setup) DeclineHooks() error {
	if err := config.KeepHooks(os.Getenv("HOME"), s.Folder, false); err != nil {
		return err
	}
	s.Done = append(s.Done, "Declined "+hooksOnThisMachine)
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
		if _, answered := w.config.Hooks[place.Folder]; untold.Created && !answered {
			notices = append(notices, fmt.Sprintf("the repository of the records was created in %s; to have it look for secrets and correct the markdown, "+
				"run xp setup, which asks the person before it installs anything", place.Folder))
		}
	}
	return notices
}
