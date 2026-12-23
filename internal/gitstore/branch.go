package gitstore

import (
	"fmt"
	"strings"
)

// onBranchOfRemote answers where this host is after it took the name that the remote gives its default branch, when
// the remote never had the branch of this host from xp: sent as it is, that branch would be a second one there, beside
// the records of the other hosts. A remote whose HEAD has no commit, as an empty one, names none and takes this one.
func (s Store) onBranchOfRemote(remote *allowance, at position) (position, error) {
	if at.tip != "" || at.known != "" {
		return at, nil
	}
	named, err := s.defaultBranch(remote)
	if err != nil || named == "" || named == at.branch {
		return at, err
	}
	if err := s.locked(func(w writer) error { return w.whole().changeBranch(at.branch, named) }); err != nil {
		return at, err
	}
	return s.unlocked().ends()
}

func (s Store) defaultBranch(remote *allowance) (string, error) {
	answer, err := s.askOverNetwork(remote, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", err
	}
	named, hasCommits := "", false
	for line := range strings.Lines(answer) {
		// The pattern is also the end of the name of what a remote that is not bare fetched from another.
		what, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if name != "HEAD" {
			continue
		}
		if branch, names := strings.CutPrefix(what, "ref: refs/heads/"); names {
			named = branch
		} else {
			hasCommits = true
		}
	}
	if !hasCommits {
		return "", nil
	}
	return named, nil
}

// changeBranch takes the commits of this host to a branch of another name, in steps that each leave the repository
// whole, so that a command that is killed between two of them loses nothing and the next one goes on. A branch of that
// name that this host has with other commits is of a person, and stays as it is.
func (w writer) changeBranch(from, to string) error {
	at, err := w.ends()
	if err != nil || at.branch != from {
		return err
	}
	taken, err := w.ask("rev-parse", "--verify", "--quiet", "refs/heads/"+to)
	if err != nil {
		return err
	}
	if taken != "" && taken != at.head {
		behind, err := w.isInside(taken, at.head)
		if err != nil {
			return err
		}
		if !behind {
			return stuck{fmt.Errorf("the remote keeps the records on its default branch, %[1]s, and this host has them on %[2]s and has another branch %[1]s, "+
				"with other commits, so xp neither joins nor sends; give that branch another name in %[3]s, with git branch --move %[1]s and the new name, and run xp sync",
				to, from, w.root)}
		}
	}
	if at.head != "" && taken != at.head {
		if _, err := w.run(nil, "update-ref", "refs/heads/"+to, at.head, taken); err != nil {
			return err
		}
	}
	if _, err := w.run(nil, "symbolic-ref", "HEAD", "refs/heads/"+to); err != nil || at.head == "" {
		return err
	}
	_, err = w.run(nil, "update-ref", "-d", "refs/heads/"+from, at.head)
	return err
}
