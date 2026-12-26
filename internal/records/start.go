package records

import (
	"maps"
	"slices"

	"go.yaml.in/yaml/v4"
)

const (
	pending    = "pending"
	inProgress = "in_progress"
)

// Start is when an item was started, on which host and by whom, each as far as the file says it.
type Start struct{ At, On, By string }

const reasonField = "field discard_reason"

// The fields that say where the work on a record is join as one, because a part of one side with a part of the
// other is what nobody wrote, as an item that is pending and started.
var (
	startFields = []string{"field started_at", "field started_on", "field started_by"}
	workFields  = append([]string{"field status", "field closed_at", reasonField, "field status_before_deletion", "field deleted_at",
		"field agent", "field worktree", "field branch"}, startFields...)
)

// work is what one version of a record says of the work on it.
type work struct {
	status    string
	isStarted bool
	start     Start
	holder    Holder
}

// What a person put in progress by hand is started, and nobody is known to have it.
func workIn(text string) work {
	d, broken := open([]byte(text), nil)
	if broken != nil {
		return work{}
	}
	fields := map[string]string{}
	for n := 0; n+1 < len(d.fields.Content); n += 2 {
		if value := d.fields.Content[n+1]; value.Kind == yaml.ScalarNode {
			fields[d.fields.Content[n].Value] = value.Value
		}
	}
	w := work{status: fields["status"]}
	if w.status == "" || w.status == pending {
		return w
	}
	w.start = Start{At: fields["started_at"], On: fields["started_on"], By: fields["started_by"]}
	w.holder = Holder{Agent: fields["agent"], Worktree: fields["worktree"], Branch: fields["branch"]}
	w.isStarted = w.status == inProgress || w.start != Start{}
	return w
}

// Lost is the start that the other side has, and what the item became since on one of the two, if it is in
// progress no more.
type Lost struct {
	Start
	Holder
	Became string
	Here   bool
	// What this host did, when it was not to start the item: it put it back to pending.
	Undone string
}

// LostStart answers the start that the other side has when each side started the item without seeing the
// other, or what the other side made of the item that was started here. What is there stays, because it is
// already where every host sees it, whatever the clocks say.
func LostStart(base, ours, theirs []byte) (lost Lost, isLost bool) {
	before, here, other := workIn(string(base)), workIn(string(ours)), workIn(string(theirs))
	isLost = here.isStartedSince(before) && (other.isStartedSince(before) && other.start != here.start && other.start != Start{} ||
		here.status == inProgress && other.isOver() && other.status != before.status) ||
		here.status == pending && other.undoes(here, before)
	lost.Start, lost.Holder = other.start, other.holder
	if here.status == pending {
		lost.Undone = pending
	}
	if other.status != inProgress {
		lost.Became = other.status
	} else if here.status != inProgress {
		lost.Became, lost.Here = here.status, true
	}
	return lost, isLost
}

func (w work) isStartedSince(before work) bool {
	return w.isStarted && (!before.isStarted || w.start != before.start)
}

// UndoneThere answers the status that the other side gave to the item without seeing that it was concluded
// here, with the conclusion, or nothing when it did not.
func UndoneThere(base, ours, theirs []byte) (undone, became string) {
	before, here, other := workIn(string(base)), workIn(string(ours)), workIn(string(theirs))
	if !here.undoes(other, before) {
		return "", ""
	}
	return other.status, here.status
}

// IsTheSameWork tells whether two versions have the same status and the same start.
func IsTheSameWork(a, b []byte) bool { return workIn(string(a)) == workIn(string(b)) }

// undoes tells of a conclusion that stays over what the other side did to an item that is open there.
func (w work) undoes(other, before work) bool {
	return w.isConcluded() && !before.isConcluded() && other.isOpen() && (other.status != before.status || other.start != before.start)
}

func (w work) isConcluded() bool { return w.status == "done" || w.status == "discarded" }

func (w work) isOpen() bool { return IsOpen(w.status) }

// IsOpen is of a status that is still to be done, pending or in progress.
func IsOpen(status string) bool { return status == pending || status == inProgress }

func (i Item) IsOpen() bool { return IsOpen(i.Status) }

// IsBlocked is of what is open alone, because another host may end an item that this one blocks.
func (i Item) IsBlocked() bool { return i.IsOpen() && i.Blocked != "" }

func (w work) isOver() bool {
	return slices.Contains([]string{"done", "discarded", "deleted"}, w.status)
}

// joinedWork is what the fields of the work say after a join, by the name of each part, or both sides when
// only a person can choose.
type joinedWork struct {
	parts        map[string]string
	ours, theirs string
	isShown      bool
	// What both sides ended in the same way may have a reason from each, and no one is lost for the other.
	reasonIsApart bool
}

func (j *joinedWork) has(name string) bool {
	return j != nil && slices.Contains(workFields, name) && (name != reasonField || !j.reasonIsApart)
}

func joinWork(versions [3][]part, texts [3]string) *joinedWork {
	before, here, other := workIn(texts[0]), workIn(texts[1]), workIn(texts[2])
	base, ours, theirs := workParts(versions[0]), workParts(versions[1]), workParts(versions[2])
	apart := here.status == other.status
	_, isLost := LostStart([]byte(texts[0]), []byte(texts[1]), []byte(texts[2]))
	switch {
	case maps.Equal(ours, theirs), maps.Equal(theirs, base):
		return &joinedWork{parts: ours, reasonIsApart: apart}
	case maps.Equal(ours, base), isLost && here.status == inProgress, other.undoes(here, before),
		here.isOver() && here.status == other.status,
		here.status == pending && other.status == inProgress && other.isStartedSince(before):
		return &joinedWork{parts: theirs, reasonIsApart: apart}
	case isLost && other.status == inProgress:
		for _, name := range startFields {
			ours[name] = theirs[name]
		}
		return &joinedWork{parts: ours, reasonIsApart: apart}
	case here.undoes(other, before), here.status == inProgress && here.isStartedSince(before) && other.isOfNobody():
		return &joinedWork{parts: ours, reasonIsApart: apart}
	}
	joined := joinedWork{reasonIsApart: apart}
	for _, name := range workFields {
		joined.ours += ours[name]
		joined.theirs += theirs[name]
	}
	return &joined
}

// isOfNobody tells of what went back to pending, or was put in progress by hand with nobody in it.
func (w work) isOfNobody() bool {
	return w.status == pending || w.status == inProgress && w.start == Start{}
}

func workParts(parts []part) map[string]string {
	found := map[string]string{}
	for _, p := range parts {
		if slices.Contains(workFields, p.name) {
			found[p.name] = p.text
		}
	}
	return found
}

// take answers the text of one part; a conflict comes whole where the first of them is.
func (j *joinedWork) take(name string, lines JoinLines) (string, bool, error) {
	if j.parts != nil {
		return j.parts[name], true, nil
	}
	if j.isShown {
		return "", false, nil
	}
	j.isShown = true
	return lines("", j.ours, j.theirs)
}
