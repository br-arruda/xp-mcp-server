package gitstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

const noticesFile = "xp-notices"

// Notices are what joins did to what this host wrote, and that the repository was created, until the person is told. They are in a file, because the
// command that joins may be interrupted before it says them, and no other would find them again.
type Notices struct {
	Renumbered []Renumbered
	Started    []AlreadyStarted
	Created    bool
	// The last join whose notices were left here, so that they are not told again when the command that finishes it leaves them once more.
	Join string `json:",omitempty"`
	// A merge that a command opened and did not tell, which xp sync tells before it concludes it.
	Merge *toSolve `json:",omitempty"`
	// The projects created here, by their folder, whose repository may have another backlog under another host that was not
	// here yet. They tell nothing until it is.
	MayBeSecond []string `json:",omitempty"`
}

func (n Notices) isEmpty() bool {
	return len(n.Renumbered)+len(n.Started)+len(n.MayBeSecond) == 0 && !n.Created && n.Merge == nil
}

// Untold answers the notices that no command has given yet.
func (s Store) Untold() (Notices, error) {
	var untold Notices
	content, err := os.ReadFile(s.git(noticesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return untold, nil
	}
	if err == nil {
		err = json.Unmarshal(content, &untold)
	}
	if err != nil {
		return Notices{}, fmt.Errorf("%s: %w", s.git(noticesFile), err)
	}
	return untold, nil
}

// Told forgets the notices given to the person, and no other that came meanwhile.
func (s Store) Told(told Notices) error {
	if told.isEmpty() {
		return nil
	}
	return s.locked(func(w writer) error {
		untold, err := w.Untold()
		if err != nil {
			return err
		}
		untold.Renumbered = slices.DeleteFunc(untold.Renumbered, func(one Renumbered) bool { return slices.Contains(told.Renumbered, one) })
		untold.Started = slices.DeleteFunc(untold.Started, func(one AlreadyStarted) bool { return slices.Contains(told.Started, one) })
		untold.MayBeSecond = slices.DeleteFunc(untold.MayBeSecond, func(one string) bool { return slices.Contains(told.MayBeSecond, one) })
		untold.Created = untold.Created && !told.Created
		return w.leaveUntold(untold)
	})
}

func (w writer) leaveUntold(untold Notices) error {
	if _, unfinished := os.Lstat(w.git(joinFile)); untold.isEmpty() && unfinished != nil {
		return os.RemoveAll(w.git(noticesFile))
	}
	return w.leave(noticesFile, untold)
}

// untoldMerge answers the merge that is open, when no command told it yet, and forgets it.
func (w writer) untoldMerge() (*toSolve, error) {
	// As in leaveToTell, a file that cannot be read stops nothing.
	untold, _ := w.Untold()
	merge := untold.Merge
	if merge == nil {
		return nil, nil
	}
	untold.Merge = nil
	if w.merging() != merge.Merging {
		merge = nil
	}
	return merge, w.leaveUntold(untold)
}

// leaveToTell may be given the same again, by the command that finishes a join, also after they were told.
func (w writer) leaveToTell(found Notices) error {
	if found.isEmpty() {
		return nil
	}
	// A file that cannot be read would stop each join from here on.
	untold, _ := w.Untold()
	if found.Merge != nil {
		untold.Merge = found.Merge
	}
	if found.Join != "" && found.Join == untold.Join {
		return w.leave(noticesFile, untold)
	}
	untold.Join = found.Join
	untold.Created = untold.Created || found.Created
	for _, one := range found.Renumbered {
		if !slices.Contains(untold.Renumbered, one) {
			untold.Renumbered = append(untold.Renumbered, one)
		}
	}
	for _, one := range found.Started {
		if !slices.Contains(untold.Started, one) {
			untold.Started = append(untold.Started, one)
		}
	}
	return w.leave(noticesFile, untold)
}

func (s Store) KeepMayBeSecond(project string) (isNew bool, err error) {
	err = s.locked(func(w writer) error {
		// As in leaveToTell, a file that cannot be read stops nothing.
		untold, _ := w.Untold()
		if slices.Contains(untold.MayBeSecond, project) {
			return nil
		}
		isNew = true
		untold.MayBeSecond = append(untold.MayBeSecond, project)
		return w.leave(noticesFile, untold)
	})
	return isNew, err
}
