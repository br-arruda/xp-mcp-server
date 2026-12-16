package records

import (
	"slices"

	"go.yaml.in/yaml/v4"
)

const inProgress = "in_progress"

// Start is when an item was started, on which host and by whom, each as far as the file says it.
type Start struct{ At, On, By string }

var startFields = []string{"field started_at", "field started_on", "field started_by"}

const statusField = "field status"

// work is what one version of a record says of the work on it.
type work struct {
	status    string
	isStarted bool
	start     Start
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
	if w.status == "" || w.status == "pending" {
		return w
	}
	w.start = Start{At: fields["started_at"], On: fields["started_on"], By: fields["started_by"]}
	w.isStarted = w.status == inProgress || w.start != Start{}
	return w
}

// Lost is the start that the other side has, and what the item became since on one of the two, if it is in
// progress no more.
type Lost struct {
	Start
	Became string
	Here   bool
}

// LostStart answers the start that the other side has when each side started the item without seeing the
// other. That one stays, because it is already where every host sees it, whatever the clocks say.
func LostStart(base, ours, theirs []byte) (lost Lost, isLost bool) {
	before, here, other := workIn(string(base)), workIn(string(ours)), workIn(string(theirs))
	isLost = here.isStarted && other.isStarted && other.start != Start{} &&
		here.start != other.start && !here.hasTheStartOf(before) && !other.hasTheStartOf(before)
	lost.Start = other.start
	if other.status != inProgress {
		lost.Became = other.status
	} else if here.status != inProgress {
		lost.Became, lost.Here = here.status, true
	}
	return lost, isLost
}

func (w work) hasTheStartOf(other work) bool {
	return w.isStarted == other.isStarted && w.start == other.start
}

// withTheirStart leaves only the other side with a start. And to be in progress is then where both began,
// so that what one did after it, as to conclude the item, is taken.
func withTheirStart(versions [3][]part, texts [3]string) [3][]part {
	for n := range 2 {
		versions[n] = slices.DeleteFunc(versions[n], func(p part) bool { return slices.Contains(startFields, p.name) })
	}
	for n := range 2 {
		if workIn(texts[n+1]).status != inProgress {
			continue
		}
		from, to := statusIn(versions[n+1]), statusIn(versions[0])
		if from >= 0 && to >= 0 {
			versions[0][to] = versions[n+1][from]
		}
		break
	}
	return versions
}

func statusIn(parts []part) int {
	return slices.IndexFunc(parts, func(p part) bool { return p.name == statusField })
}
