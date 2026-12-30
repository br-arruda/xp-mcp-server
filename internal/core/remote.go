package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/config"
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

// exchanges gathers what each network step of one command did, by the place of the records.
type exchanges struct {
	places, synced, brought []config.Place
	last                    map[config.Place]gitstore.Outcome
	// The numbers that changed in this command, and the starts that were lost after its write.
	renumbered []Renumbered
	lost       []gitstore.AlreadyStarted
	// What the answer has to tell, also of a command that was interrupted before it did.
	given map[config.Place]gitstore.Notices
	met   gitstore.Met
	// The project of the last write, for the answer to name it.
	wroteIn string
}

func (w Workspace) exchange(place config.Place) gitstore.Outcome {
	return w.keep(place, w.storeIn(place).Exchange())
}

// BringNow is for who judges by what every host has now, as before a start. It is done once in a command, so
// that what was read after it is what is written over.
func (w Workspace) BringNow(label string) {
	if w.exchanges == nil {
		return
	}
	// What is wrong with the choice of the project is said by the reading that follows.
	named, _ := w.nameProject(label)
	for _, place := range w.placesOf(named.label) {
		if !slices.Contains(w.exchanges.brought, place) {
			w.exchanges.brought = append(w.exchanges.brought, place)
			w.keep(place, w.storeIn(place).ExchangeNow())
		}
	}
}

func (w Workspace) keep(place config.Place, out gitstore.Outcome) gitstore.Outcome {
	w.tellOf(place)
	w.exchanges.last[place] = out
	w.exchanges.renumbered = append(w.exchanges.renumbered, out.Renumbered...)
	return out
}

// tellOf makes the answer give also what waits to be told of a place.
func (w Workspace) tellOf(place config.Place) {
	if !slices.Contains(w.exchanges.places, place) {
		w.exchanges.places = append(w.exchanges.places, place)
	}
}

// Told forgets what was to be told, after the person or the assistant has it. What it cannot forget is told again.
func (w Workspace) Told() error {
	if w.exchanges == nil {
		return nil
	}
	var failed []error
	for place, given := range w.exchanges.given {
		failed = append(failed, w.storeIn(place).Briefly(&w.exchanges.met).Told(given))
	}
	clear(w.exchanges.given)
	return errors.Join(failed...)
}

// untoldStarts and untoldNumbers pass over a file that cannot be read, which the next join writes again.
func (w Workspace) untoldStarts(place config.Place) []gitstore.AlreadyStarted {
	untold, _ := w.storeIn(place).Untold()
	given := w.exchanges.given[place]
	given.Started = untold.Started
	w.exchanges.given[place] = given
	return untold.Started
}

func (w Workspace) untoldNumbers(place config.Place) []Renumbered {
	untold, _ := w.storeIn(place).Untold()
	given := w.exchanges.given[place]
	given.Renumbered = untold.Renumbered
	w.exchanges.given[place] = given
	shown := w.storeIn(place).WithCommits(untold.Renumbered)
	for n := range shown {
		shown[n].Project = strings.TrimPrefix(shown[n].Project, w.name()+"/")
	}
	return shown
}

// placesOf answers where the project may be; without its label, any place of this repository may have it.
func (w Workspace) placesOf(label string) []config.Place {
	if label != "" {
		return []config.Place{w.config.Of(w.name(), label)}
	}
	return w.config.AllOf(w.name())
}

// refresh passes over what BringNow already brought in this command, or could not.
func (w Workspace) refresh(places []config.Place) {
	for _, place := range places {
		if !slices.Contains(w.exchanges.brought, place) {
			w.keep(place, w.toRead(place).Exchange())
		}
	}
}

func (w Workspace) mayLackWhatIsRemote(place config.Place) bool {
	return place.Remote != "" && !w.exchanges.last[place].UpToDate
}

// lookAgain asks each remote that the last step passed over with nothing to say, because another look was recent or
// another command was at it. It answers whether there was one.
func (w Workspace) lookAgain(places []config.Place) (looked bool) {
	for _, place := range places {
		if w.mayLackWhatIsRemote(place) && w.exchanges.last[place].Reason == "" {
			w.keep(place, w.toRead(place).ExchangeNow())
			looked = true
		}
	}
	return looked
}

// Remote answers nothing when all is sent and what is here is what the remote has, or when there is none.
func (w Workspace) Remote() *Remote {
	if w.exchanges == nil {
		return nil
	}
	var remote Remote
	for _, place := range w.exchanges.places {
		remote.Renumbered = append(remote.Renumbered, w.untoldNumbers(place)...)
	}
	remote.said = w.sayRenumbered(remote.Renumbered)
	for _, place := range w.exchanges.places {
		remote.said = append(remote.said, w.saySecondBacklogs(place)...)
		out := w.exchanges.last[place]
		remote.Waiting += out.Waiting
		if text := waits(out); text != "" {
			remote.said = append(remote.said, said{text: text})
		}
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
	place := w.config.Of(w.name(), label)
	untold, _ := w.storeIn(place).Untold()
	if !slices.ContainsFunc(untold.Renumbered, func(one Renumbered) bool { return one.Project == w.name()+"/"+label && names.has(one) }) {
		return nil
	}
	w.tellOf(place)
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
	place := w.config.Of(w.name(), label)
	out := w.exchange(place)
	w.exchanges.lost = out.Started
	if out.Arrived == 0 && len(out.Renumbered) == 0 {
		return nil
	}
	var numbers newNumbers
	for _, record := range out.Renumbered {
		if record.Project == w.name()+"/"+label {
			numbers = append(numbers, record)
		}
	}
	err := w.storeIn(place).Briefly(&w.exchanges.met).Read(func(tree fs.FS) error {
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
	if w.repository == (Repository{}) {
		return Synced{}, errNotOpened
	}
	var synced Synced
	var refusals []error
	hasRemote := false
	for _, place := range w.config.AllOf(w.name()) {
		if place.Remote == "" {
			continue
		}
		hasRemote = true
		out := w.storeIn(place).Sync()
		if !slices.Contains(slices.Concat(w.exchanges.places, w.exchanges.synced), place) {
			w.exchanges.synced = append(w.exchanges.synced, place)
		}
		renumbered := w.untoldNumbers(place)
		synced.Conflicts = append(synced.Conflicts, out.Conflicts...)
		synced.Waiting += out.Waiting
		synced.Renumbered = append(synced.Renumbered, renumbered...)
		synced.said = slices.Concat(synced.said, w.sayRenumbered(renumbered), whatWasDone(out), w.saySecondBacklogs(place))
		if text := waits(out); text != "" && len(out.Conflicts) > 0 {
			synced.said = append(synced.said, said{text: text})
		} else if text != "" {
			refusals = append(refusals, errors.New(text))
		}
	}
	if !hasRemote {
		return Synced{}, errors.New("the records of this repository have no remote; write its address as remote in the config.toml of xp")
	}
	synced.Done = synced.Sentences(PlainCommit)
	if len(refusals) > 0 {
		return synced, errors.Join(refusals...)
	}
	return synced, nil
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
