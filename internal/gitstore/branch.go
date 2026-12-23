package gitstore

import (
	"fmt"
	"slices"
	"strings"
)

// onBranchOfRemote answers where this host is after it took the name of the branch of the remote that holds the
// records, when the remote never had the branch of this host from xp: sent as it is, that branch would be a second one
// there, beside the records of the other hosts. A remote with no branch takes the one of this host.
func (s Store) onBranchOfRemote(remote *allowance, at position) (position, error) {
	if at.tip != "" || at.known != "" {
		return at, nil
	}
	shared, err := s.branchToShare(remote, at.branch)
	if err != nil || shared == at.branch {
		return at, err
	}
	if err := s.locked(func(w writer) error { return w.whole().changeBranch(at.branch, shared) }); err != nil {
		return at, err
	}
	return s.unlocked().ends()
}

// branchToShare answers the default branch of the remote, the one that its HEAD names. A HEAD may name a branch that
// has no commit, or none at all, beside the records: then the only branch that is there holds them, and of several only
// the one of the name of this host can be told for theirs. With no branch there, it is the one of this host.
func (s Store) branchToShare(remote *allowance, own string) (string, error) {
	answer, err := s.askOverNetwork(remote, "ls-remote", "--symref", "origin", "HEAD", "refs/heads/*")
	if err != nil {
		return "", err
	}
	named, branches := "", []string(nil)
	for line := range strings.Lines(answer) {
		// A pattern is also the end of the name of what a remote that is not bare fetched from another.
		what, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if branch, isBranch := strings.CutPrefix(name, "refs/heads/"); isBranch {
			branches = append(branches, branch)
		} else if branch, names := strings.CutPrefix(what, "ref: refs/heads/"); names && name == "HEAD" {
			named = branch
		}
	}
	switch {
	case slices.Contains(branches, named):
		return named, nil
	case len(branches) == 0 || slices.Contains(branches, own):
		return own, nil
	case len(branches) == 1:
		return branches[0], nil
	}
	last := len(branches) - 1
	return "", stuck{fmt.Errorf("the remote has the branches %s and %s, and its HEAD names none of them, so xp cannot tell which one holds the records, and neither joins nor sends; "+
		"choose one by giving its name to the branch of this host, with git branch --move %s and that name in %s, and run xp sync",
		strings.Join(branches[:last], ", "), branches[last], own, s.root)}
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
