package gitstore

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	networkFile = "xp-network"
	stateFile   = "xp-exchange"
	knownRefs   = "refs/xp/known"
)

// The limits of the network step, which count only the time that git waits on the remote, as slow does. A
// read fetches when the last fetch is older than recent; after a failure in which the remote made somebody
// wait, nobody waits again before pause.
var (
	networkLimit = 10 * time.Second
	syncLimit    = 2 * time.Minute
	recent       = time.Minute
	pause        = time.Minute
	slow         = time.Second
)

// Outcome is what a network step did, and why what was asked of it was not done.
type Outcome struct {
	// The commits that are here and not on the remote, and why, or why what is new there is not here.
	Waiting int
	Reason  string

	// What was changed by hand waits too, and all that is new on the remote is here.
	ByHand bool

	// This step asked the remote, and all that is new there is here.
	UpToDate bool

	// The refusal of who goes on only by what is on the remote, when this step waited in vain for another xp.
	Held error

	Arrived, Sent int
	Concluded     bool
	// The files that a person has to correct, when a merge was opened.
	Conflicts  []string
	Renumbered []Renumbered
	Started    []AlreadyStarted
}

// AlreadyStarted is an item that this host started when another, which it had not seen, had already done it,
// or that it opened when another concluded it. What the other did stays.
type AlreadyStarted struct {
	// The folder of the project in the repository of the records.
	Project string `json:"project"`
	Type    string `json:"type"`
	Number  int    `json:"number"`
	On      string `json:"started_on,omitempty"`
	By      string `json:"started_by,omitempty"`
	At      string `json:"started_at,omitempty"`
	records.Holder
	// The status that one of the two hosts gave it since, when it is in progress no more.
	Became     string `json:"became,omitempty"`
	BecameHere bool   `json:"became_here,omitempty"`
	// The status that this host gave the item, when what did not stay gave way to a conclusion.
	Undone string `json:"undone,omitempty"`
}

// Renumbered is a record that took another number because another host created one with the same.
type Renumbered struct {
	// The folder of the project in the repository of the records.
	Project string `json:"project"`
	Type    string `json:"type"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	// The commit of the other host that created the number, and the one here that renumbered.
	Created Commit `json:"created_there"`
	Changed Commit `json:"renumbered_here"`
}

// stuck is what only a person solves, so that each command does not go over the network for it.
type stuck struct{ error }

func (s stuck) Unwrap() error { return s.error }

// held is what a hook refuses, which the next write may find corrected.
type held struct{ error }

func (h held) Unwrap() error { return h.error }

// cutOff is what stopped the join when the remote was not reached either, which would be lost behind it.
type cutOff struct {
	error
	unreached error
}

func (c cutOff) Unwrap() error { return c.error }

func heldByHooks(err error) error {
	_, refused := errors.AsType[Refused](err)
	_, unable := errors.AsType[Unable](err)
	if _, other := errors.AsType[OtherHooks](err); refused || unable || other {
		return held{err}
	}
	return err
}

// position is where this host is and where it last saw the remote, with how many commits only each has.
type position struct {
	branch, head, tip, known string
	ahead, behind            int
	merging                  bool
}

func (p position) tracking() string { return "refs/remotes/origin/" + p.branch }

func (p position) mark() string { return fmt.Sprint(p.branch, p.tip, p.behind > 0, p.merging) }

func (w writer) position() (position, error) {
	at, err := w.ends()
	if err != nil {
		return at, err
	}
	if at.head != "" {
		if at.ahead, err = w.count(at.tip, at.head); err != nil {
			return at, err
		}
	}
	if at.tip != "" {
		at.behind, err = w.count(at.head, at.tip)
	}
	return at, err
}

// ends is the position without how many commits only each side has, which takes git longer to answer.
func (w writer) ends() (position, error) {
	head, err := os.ReadFile(w.git("HEAD"))
	if err != nil {
		return position{}, err
	}
	branch, onBranch := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: refs/heads/")
	if !onBranch {
		return position{}, fmt.Errorf("the repository of the records, %s, is not on a branch; finish the rebase, or go back with git switch", w.root)
	}
	at := position{branch: branch}
	_, err = os.Stat(w.git("MERGE_HEAD"))
	at.merging = err == nil
	refs, err := w.run(nil, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads/"+branch, at.tracking(), knownRefs+"/"+branch)
	if err != nil {
		return at, err
	}
	for line := range strings.Lines(refs) {
		name, sha, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch name {
		case "refs/heads/" + branch:
			at.head = sha
		case at.tracking():
			at.tip = sha
		case knownRefs + "/" + branch:
			at.known = sha
		}
	}
	return at, nil
}

// count answers how many commits are in some histories and not in another, which may be empty.
func (w writer) count(without string, in ...string) (int, error) {
	if len(in) == 0 || len(in) == 1 && in[0] == without {
		return 0, nil
	}
	args := append([]string{"rev-list", "--count"}, in...)
	if without != "" {
		args = append(args, "^"+without)
	}
	answer, err := w.ask(args...)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(answer)
}

func (w writer) isInside(commit, history string) (bool, error) {
	if history == "" {
		return false, nil
	}
	_, err := w.run(nil, "merge-base", "--is-ancestor", commit, history)
	if failure, failed := errors.AsType[gitFailure](err); failed && failure.code == 1 {
		return false, nil
	}
	return err == nil, err
}

// state is what one command leaves to the next about the remote.
type state struct {
	Fetched, PausedUntil time.Time
	Reason               string
	ByHand               bool
	// Where things were when only a person could go on, or nothing.
	Stuck string
	// Why the remote was not reached, when Reason is of what is here, which a person may change in the pause.
	Unreached string
}

func (s Store) readState() state {
	var left state
	// One that cannot be read is as none: the next step writes it again.
	if content, err := os.ReadFile(s.git(stateFile)); err != nil || json.Unmarshal(content, &left) != nil {
		return state{}
	}
	return left
}

// leave never leaves half of a file of xp in the folder of git.
func (s Store) leave(file string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	written, err := os.CreateTemp(s.git(), file+"-*")
	if err != nil {
		return inuse.Refused(s.git(file), err)
	}
	_, err = written.Write(content)
	if err = errors.Join(err, written.Close()); err == nil {
		err = inuse.Replace(written.Name(), s.git(file), nil)
	}
	if err != nil {
		return errors.Join(err, os.Remove(written.Name()))
	}
	return nil
}

// A date in the future is of a clock that was corrected, and counts as none.
func (left state) isOld(now time.Time) bool {
	return now.Sub(left.Fetched) > recent || left.Fetched.After(now)
}

func (left state) isPaused(now time.Time) bool {
	return now.Before(left.PausedUntil) && left.PausedUntil.Sub(now) <= pause
}

func (left state) asksForTheNetwork(at position, now time.Time) bool {
	isStuck := left.Stuck == at.mark() || left.Stuck == at.mark()+at.head
	return left.isOld(now) || (at.ahead > 0 || left.Stuck != "") && !isStuck
}

// Exchange sends what waits here and brings what is new on the remote, when it is time to; it never
// fails, because what is here is already written. Without a remote it does nothing.
func (s Store) Exchange() Outcome { return s.exchangeInTime(false) }

// ExchangeNow does it however recent the last fetch is, and waits for another command that is at work with
// the remote. After a failure that made somebody wait, it does not wait again either.
func (s Store) ExchangeNow() Outcome { return s.exchangeInTime(true) }

func (s Store) exchangeInTime(now bool) Outcome {
	if s.remote == "" {
		return Outcome{}
	}
	left := s.readState()
	if _, err := os.Stat(s.git("HEAD")); err == nil {
		at, err := s.unlocked().position()
		if err != nil {
			return Outcome{Reason: s.said(err)}
		}
		if left.isPaused(time.Now()) && left.Unreached == "" || !now && !left.asksForTheNetwork(at, time.Now()) {
			return Outcome{Waiting: at.ahead, Reason: left.Reason, ByHand: left.ByHand}
		}
	}
	return s.exchange(networkLimit, now, false)
}

// Sync does the same at once, whatever happened before; it concludes the merge that is open, and opens
// one when there is a conflict.
func (s Store) Sync() Outcome { return s.exchange(syncLimit, true, true) }

func (s Store) exchange(limit time.Duration, now, asked bool) (out Outcome) {
	remote := newAllowance(limit)
	lock, err := s.networkLock(now && (asked || !s.readState().isPaused(time.Now())))
	defer func() { _ = lock.Close() }()
	if err == nil {
		err = s.locked(writer.open)
	}
	if err == nil || errors.Is(err, errBusy) {
		// The command that had the lock may have failed meanwhile.
		if left := s.readState(); !asked && left.isPaused(time.Now()) {
			remote.denied = errors.New(cmp.Or(left.Unreached, left.Reason))
			if left.Unreached == "" || errors.Is(err, errBusy) {
				at, _ := s.unlocked().position()
				return Outcome{Waiting: at.ahead, Reason: remote.denied.Error()}
			}
		}
	}
	if err == nil {
		err = s.meet(remote, now, asked, &out)
	}
	at, lost := s.unlocked().position()
	out.Waiting = at.ahead
	out.Renumbered = s.WithCommits(out.Renumbered)
	// What was not asked for goes with the next command.
	if _, isHeld := errors.AsType[Held](err); isHeld && !asked {
		out.Held, err = err, errWriting
	}
	if errors.Is(err, errBusy) && now && !asked {
		out.Held = fmt.Errorf("another command of xp is at work with the remote of the records in %s, so nothing was done after a wait of %v; "+
			"it ends by itself; try again then", s.root, lockLimit)
	}
	if errors.Is(err, errBusy) || errors.Is(err, errWriting) {
		if out.Waiting > 0 || now {
			out.Reason = err.Error()
		}
		return out
	}
	if err = errors.Join(err, lost); err != nil {
		out.Reason = s.whyNot(err, limit)
	}
	left := state{Fetched: time.Now(), Reason: out.Reason, ByHand: out.ByHand}
	cut, failed := errors.AsType[cutOff](err)
	if failed {
		left.Unreached = s.whyNot(cut.unreached, limit)
	}
	if _, isStuck := errors.AsType[stuck](err); isStuck {
		left.Stuck = at.mark()
	} else if _, isHeld := errors.AsType[held](err); isHeld {
		left.Stuck = at.mark() + at.head
	} else if err != nil && !remote.used && !errors.Is(err, remote.denied) {
		// It passes by itself, so it is not for the next command to tell.
		return out
	} else if err != nil {
		left.Fetched, failed = time.Time{}, true
	}
	if !remote.used {
		was := s.readState()
		left.Fetched, left.PausedUntil, left.Unreached = was.Fetched, was.PausedUntil, cmp.Or(was.Unreached, was.Reason)
	} else if failed && remote.spent() >= slow {
		left.PausedUntil = time.Now().Add(pause)
	}
	if err := s.leave(stateFile, left); err != nil && out.Reason == "" {
		out.Reason = err.Error()
		// The whole error says that nothing was written, and the records were.
		if cause, _, inUse := inuse.Stopped(err); inUse {
			out.Reason = cause
		}
	}
	return out
}

// ofTheExchange has a refusal say what became of the exchange: the write before it was recorded, and who reads that
// nothing was written, and to try again, would make it twice.
var ofTheExchange = strings.NewReplacer(
	"nothing was written", yetToExchange, "nothing was changed", yetToExchange,
	"try again once it", "the next exchange goes on once it", "try again", "run xp sync",
)

const yetToExchange = "what was not exchanged with the remote yet waits"

func (s Store) whyNot(err error, limit time.Duration) string {
	if errors.Is(err, errNoAnswer) {
		return fmt.Sprintf("the remote did not answer in %v", limit)
	}
	// What git says, which may be of the remote, is left as it is.
	if _, isOfGit := errors.AsType[gitFailure](err); isOfGit {
		return s.said(err)
	}
	return ofTheExchange.Replace(s.said(err))
}

// meet goes on until both sides have the same, or says why they cannot. The network is used with no
// lock of xp, so what another command writes meanwhile goes in the next round.
func (s Store) meet(remote *allowance, now, asked bool, out *Outcome) error {
	if asked {
		if err := s.conclude(out); err != nil {
			return stuck{err}
		}
	}
	at, err := s.unlocked().position()
	if err != nil {
		return stuck{err}
	}
	fetches := now || remote.denied != nil || at.tip == "" || s.readState().isOld(time.Now())
	for range 10 {
		if err := s.receive(remote, at, fetches, asked, out); err != nil {
			return err
		}
		if at, err = s.unlocked().position(); err != nil || at.ahead == 0 {
			return err
		}
		// A person may have fetched since the two were joined.
		if at.behind > 0 {
			continue
		}
		if err := s.unlocked().refuseRewritten(at); err != nil {
			return err
		}
		err = s.push(remote, at)
		fetches = errors.Is(err, errRemoteIsAhead)
		if err == nil {
			out.Sent += at.ahead
			err = s.remember(at.branch, at.head)
		}
		if err != nil && !fetches {
			return err
		}
	}
	return errors.New("the remote kept changing while the commits were sent")
}

func (s Store) receive(remote *allowance, at position, fetches, asked bool, out *Outcome) error {
	var unreached error
	if fetches {
		unreached = s.fetch(remote, at)
	}
	if _, isStuck := errors.AsType[stuck](unreached); isStuck {
		return unreached
	}
	// What arrived before is joined also when the remote cannot be reached now.
	err := s.join(asked, out)
	out.ByHand = out.ByHand && unreached == nil
	if fetches {
		out.UpToDate = unreached == nil && (err == nil || out.ByHand)
	}
	if err == nil {
		return unreached
	}
	if unreached != nil {
		return cutOff{err, unreached}
	}
	return err
}

func (s Store) remember(branch, sha string) error {
	_, err := s.unlocked().run([]byte(
		"update "+knownRefs+"/"+branch+" "+sha+"\nupdate refs/remotes/origin/"+branch+" "+sha+"\n"), "update-ref", "--stdin")
	return err
}

// WithCommits answers the commits as they are shown: the address of one of this host exists only after it was sent.
func (s Store) WithCommits(renumbered []Renumbered) []Renumbered {
	if len(renumbered) == 0 {
		return nil
	}
	w := s.unlocked()
	// Without the position, only the address is left out.
	at, _ := w.position()
	shown := slices.Clone(renumbered)
	for n := range shown {
		record := &shown[n]
		sent, err := w.isInside(record.Changed.SHA, at.tip)
		record.Created = w.commitAt(record.Created.SHA, true)
		record.Changed = w.commitAt(record.Changed.SHA, err == nil && sent)
	}
	return shown
}

func (w writer) commitAt(sha string, onRemote bool) Commit {
	short, err := w.ask("rev-parse", "--short", sha)
	if err != nil {
		short = sha
	}
	if !onRemote {
		return Commit{SHA: short}
	}
	return Commit{SHA: short, URL: WebAddress(w.remote, sha)}
}
