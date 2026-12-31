package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type (
	Renumbered = gitstore.Renumbered
	Commit     = gitstore.Commit
)

// said is one sentence, or a new number, whose commits are shown as where they are read allows.
type said struct {
	text       string
	renumbered *Renumbered
	project    string
}

// PlainCommit shows a commit where nothing can be clicked.
func PlainCommit(commit Commit) string { return strings.TrimSpace(commit.SHA + " " + commit.URL) }

func inSentences(all []said, show func(Commit) string) []string {
	sentences := make([]string, len(all))
	for n, one := range all {
		sentences[n] = one.text
		if r := one.renumbered; r != nil {
			sentences[n] = fmt.Sprintf("your %s %d is now %d, because another host created %d (project %s; there: commit %s; here: commit %s)",
				r.Type, r.From, r.To, r.From, one.project, show(r.Created), show(r.Changed))
		}
	}
	return sentences
}

// Remote is what a command has to say about the remote of the records.
type Remote struct {
	Notices []string `json:"notices"`
	// How many commits are here and not there.
	Waiting    int          `json:"waiting,omitempty"`
	Renumbered []Renumbered `json:"renumbered,omitempty"`

	said []said
}

func (r Remote) Sentences(show func(Commit) string) []string { return inSentences(r.said, show) }

// exchanges gathers what each network step of one command did.
type exchanges struct {
	// Whether the records were read or written, asked to be synced, and brought before a reading.
	isLookedAt, isSynced, isBrought bool
	last                            gitstore.Outcome
	// The numbers that changed in this command, and the starts that were lost after its write.
	renumbered []Renumbered
	lost       []gitstore.AlreadyStarted
	// What the answer has to tell, also of a command that was interrupted before it did.
	given   gitstore.Notices
	met     gitstore.Met
	wroteIn string
}

func (w Workspace) exchange() gitstore.Outcome { return w.keep(w.store().Exchange()) }

// BringNow is for who judges by what every host has now, as before a start. It is done once in a command, so
// that what was read after it is what is written over.
func (w Workspace) BringNow() {
	if w.exchanges == nil || w.exchanges.isBrought {
		return
	}
	w.exchanges.isBrought = true
	w.keep(w.store().ExchangeNow())
}

func (w Workspace) keep(out gitstore.Outcome) gitstore.Outcome {
	w.exchanges.isLookedAt = true
	w.exchanges.last = out
	w.exchanges.renumbered = append(w.exchanges.renumbered, out.Renumbered...)
	return out
}

// Told forgets what was to be told, after the person or the assistant has it. What it cannot forget is told again.
func (w Workspace) Told() error {
	if w.exchanges == nil {
		return nil
	}
	given := w.exchanges.given
	w.exchanges.given = gitstore.Notices{}
	return w.store().Briefly(&w.exchanges.met).Told(given)
}

// untoldStarts and untoldNumbers pass over a file that cannot be read, which the next join writes again.
func (w Workspace) untoldStarts() []gitstore.AlreadyStarted {
	untold, _ := w.store().Untold()
	w.exchanges.given.Started = untold.Started
	return untold.Started
}

func (w Workspace) untoldNumbers() []Renumbered {
	untold, _ := w.store().Untold()
	w.exchanges.given.Renumbered = untold.Renumbered
	shown := w.store().WithCommits(untold.Renumbered)
	for n := range shown {
		shown[n].Project = path.Base(shown[n].Project)
	}
	return shown
}

// refresh passes over what BringNow already brought in this command, or could not.
func (w Workspace) refresh() {
	if !w.exchanges.isBrought {
		w.keep(w.toRead().Exchange())
	}
}

func (w Workspace) mayLackWhatIsRemote() bool {
	return w.place().Remote != "" && !w.exchanges.last.UpToDate
}

// lookAgain asks the remote that the last step passed over with nothing to say, because another look was recent or
// another command was at it. It answers whether it did.
func (w Workspace) lookAgain() bool {
	if !w.mayLackWhatIsRemote() || w.exchanges.last.Reason != "" {
		return false
	}
	w.keep(w.toRead().ExchangeNow())
	return true
}

// Remote answers nothing when all is sent and what is here is what the remote has, or when there is none.
func (w Workspace) Remote() *Remote {
	if w.exchanges == nil || !w.exchanges.isLookedAt {
		return nil
	}
	var remote Remote
	remote.Renumbered = w.untoldNumbers()
	remote.said = append(w.sayRenumbered(remote.Renumbered), w.saySecondBacklogs()...)
	remote.Waiting = w.exchanges.last.Waiting
	if text := waits(w.exchanges.last); text != "" {
		remote.said = append(remote.said, said{text: text})
	}
	if len(remote.said) == 0 {
		return nil
	}
	remote.Notices = remote.Sentences(PlainCommit)
	return &remote
}

func waits(out gitstore.Outcome) string {
	switch {
	case out.Reason == "":
		return ""
	case out.ByHand:
		return "what you changed by hand waits here to go to the remote: " + out.Reason
	case out.Waiting == 0:
		return "what is new on the remote may not be here: " + out.Reason
	case out.Waiting == 1:
		return "1 commit waits here to go to the remote: " + out.Reason
	}
	return fmt.Sprintf("%d commits wait here to go to the remote: %s", out.Waiting, out.Reason)
}

func (w Workspace) sayRenumbered(all []Renumbered) []said {
	var sentences []said
	for _, one := range all {
		sentences = append(sentences, said{renumbered: &one, project: one.Project})
	}
	return sentences
}

// A number given before the records arrived may be the one of another record now.
func (w Workspace) refuseIfRenumbered() error {
	if len(w.exchanges.renumbered) == 0 {
		return nil
	}
	return errRenumbered
}

var errRenumbered = errors.New("what arrived from the remote gave another number to a record of yours, so nothing was changed, because the number " +
	"you gave may be of another record now; look at it, and try again")

// named are the numbers that a write was given, as they were given.
type named struct{ items, iterations []string }

func (n named) has(record Renumbered) bool {
	if record.Type == iterationType {
		return slices.ContainsFunc(n.iterations, func(given string) bool {
			number, err := parseIterationNumber(given)
			return err == nil && number == record.From
		})
	}
	return slices.ContainsFunc(n.items, func(given string) bool {
		number, _, err := parseItemNumber(given)
		return err == nil && number == record.From
	})
}

// refuseOldNumbers is for who was not told yet that a number it gives is of another record now, because the
// command that found it out was interrupted. The refusal tells it, so it comes once.
func (w Workspace) refuseOldNumbers(label string, names named) error {
	untold, _ := w.store().Untold()
	if !slices.ContainsFunc(untold.Renumbered, func(one Renumbered) bool { return path.Base(one.Project) == label && names.has(one) }) {
		return nil
	}
	w.exchanges.isLookedAt = true
	return errRenumbered
}

// newNumbers tells the number a record of one project has after the join that followed the write.
type newNumbers []Renumbered

func (n newNumbers) ofItem(number int) int      { return n.of(number, false) }
func (n newNumbers) ofIteration(number int) int { return n.of(number, true) }

func (n newNumbers) of(number int, iteration bool) int {
	for _, record := range n {
		if record.From == number && (record.Type == iterationType) == iteration {
			number = record.To
		}
	}
	return number
}

// sendAnd answers again when something arrived, because the record that was written may have another
// number, or also what another host changed.
func (w Workspace) sendAnd(label string, answer func(records.Project, newNumbers) error) error {
	out := w.exchange()
	w.exchanges.lost = out.Started
	if out.Arrived == 0 && len(out.Renumbered) == 0 {
		return nil
	}
	var numbers newNumbers
	for _, record := range out.Renumbered {
		if path.Base(record.Project) == label {
			numbers = append(numbers, record)
		}
	}
	err := w.store().Briefly(&w.exchanges.met).Read(func(tree fs.FS) error {
		project, err := records.Read(tree, label)
		if err != nil {
			return err
		}
		return answer(project, numbers)
	})
	if err != nil {
		return fmt.Errorf("the change was written, and what arrived from the remote after it does not let it be shown: %w", err)
	}
	return nil
}

// Synced is what a synchronization that was asked for did.
type Synced struct {
	Done []string `json:"done"`
	// The files that a person or an assistant corrects before the next synchronization.
	Conflicts  []string     `json:"conflicts,omitempty"`
	Waiting    int          `json:"waiting,omitempty"`
	Renumbered []Renumbered `json:"renumbered,omitempty"`

	said []said
}

func (s Synced) Sentences(show func(Commit) string) []string { return inSentences(s.said, show) }

// Sync sends and brings everything now. It fails when that could not be done, except when it opened a
// merge, which is what it does with a conflict.
func (w Workspace) Sync() (Synced, error) {
	if w.organization == "" {
		return Synced{}, errNotOpened
	}
	if w.place().Remote == "" {
		return Synced{}, fmt.Errorf("the records of the organization %q have no remote; write its address as remote in the table [organizations.%[1]q] of the config.toml of xp",
			w.organization)
	}
	out := w.store().Sync()
	w.exchanges.isSynced = true
	renumbered := w.untoldNumbers()
	synced := Synced{Conflicts: out.Conflicts, Waiting: out.Waiting, Renumbered: renumbered}
	synced.said = slices.Concat(w.sayRenumbered(renumbered), whatWasDone(out), w.saySecondBacklogs())
	var refused error
	if text := waits(out); text != "" && len(out.Conflicts) > 0 {
		synced.said = append(synced.said, said{text: text})
	} else if text != "" {
		refused = errors.New(text)
	}
	synced.Done = synced.Sentences(PlainCommit)
	return synced, refused
}

func whatWasDone(out gitstore.Outcome) []said {
	var done []said
	if out.Concluded {
		done = append(done, said{text: "the merge was concluded"})
	}
	if out.Arrived > 0 {
		done = append(done, said{text: counted(out.Arrived) + " arrived from the remote"})
	}
	if out.Sent > 0 {
		done = append(done, said{text: counted(out.Sent) + " went to the remote"})
	}
	if len(done) == 0 && out.Reason == "" {
		done = append(done, said{text: "there was nothing to send and nothing new"})
	}
	return done
}

func counted(commits int) string {
	if commits == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", commits)
}

// WithNotices answers a record in JSON with what there is to say besides it: already_started, which comes first
// because it says that what was asked may not have been done, remote, reading_notices, program_notices, setup_notices and model_notices.
func (w Workspace) WithNotices(record any) ([]byte, error) {
	var fields [][]byte
	for _, part := range []any{
		struct {
			Started []AlreadyStarted `json:"already_started,omitempty"`
		}{w.AlreadyStarted()},
		record,
		struct {
			Remote *Remote `json:"remote,omitempty"`
		}{w.Remote()},
		struct {
			Notices []string `json:"reading_notices,omitempty"`
		}{w.ReadingNotices()},
		struct {
			Notices []string `json:"program_notices,omitempty"`
		}{program.Notices()},
		struct {
			Notices []string `json:"setup_notices,omitempty"`
		}{w.SetupNotices()},
		struct {
			Notices []string `json:"model_notices,omitempty"`
		}{w.ModelNotices()},
	} {
		content, err := json.Marshal(part)
		if err != nil {
			return nil, err
		}
		if inside := content[1 : len(content)-1]; len(inside) > 0 {
			fields = append(fields, inside)
		}
	}
	return slices.Concat([]byte("{"), bytes.Join(fields, []byte(",")), []byte("}")), nil
}
