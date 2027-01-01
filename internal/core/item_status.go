package core

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type StatusChange struct {
	Project  string
	Number   string
	Version  string
	Status   string
	Reason   string
	Findings string
	// What is already in the item is not given again.
	Decisions string
	Result    string
	// Where a concluded spike has its code in the repository of the code, as records.ParseCode reads it.
	Code string
	By   string
	// Only of a start.
	records.Holder
	// The one where the work starts, also only of a start.
	Repository string
	// The command runs where the work is, whatever the name of the worktree.
	IsWhereTheWorkIs bool
	// Starts also what somebody has in progress.
	TakeOver bool
}

func (w Workspace) ChangeItemStatus(change StatusChange) (Item, error) {
	name := ItemName{Project: change.Project, Number: change.Number}
	for _, given := range []*string{&change.Findings, &change.Decisions, &change.Result} {
		if strings.TrimSpace(*given) == "" {
			*given = ""
		}
	}
	for _, given := range []*string{&change.Agent, &change.Worktree, &change.Branch, &change.Repository} {
		*given = strings.TrimSpace(*given)
	}
	if change.Status == statusInProgress {
		w.BringNow()
	}
	repository, missing := w.repositoryOfWork(change)
	takenFrom, toResume := "", ""
	item, err := w.writeItem(name, named{}, findItem, func(d *draft, held records.Item) error {
		if err := checkStatusChange(d.project, held, change); err != nil {
			return err
		}
		if err := w.refuseStale(d, held, change.Version); err != nil {
			return err
		}
		takenFrom = ""
		if held.Status == statusInProgress && change.Status == statusInProgress {
			takenFrom = whoHas(held)
		}
		toResume = resumptionAround(d.project, held, change.Status)
		d.says(held.Path, change.Status)
		edits, err := editsOfStatus(change, now())
		if err != nil {
			return err
		}
		if change.Code != "" {
			edits = append(edits, editOfCode(d.project, held, change.Code))
		}
		if repository != "" && !slices.Contains(held.Repositories, repository) {
			edits = append(edits, records.SetField("repositories", append(slices.Clone(held.Repositories), repository)))
		}
		return d.edit(held.Path, edits...)
	})
	if err != nil || change.Status == statusInProgress && w.LostStart(item) {
		return item, err
	}
	item.ToResume = toResume
	if change.Status != statusInProgress {
		return item, nil
	}
	item.TakenFrom = takenFrom
	var warnings []string
	if len(item.Needs) > 0 {
		warnings = append(warnings, fmt.Sprintf("%s %d was started before what it depends on is done: %s", item.Type, item.Number, inWords(item.Needs)))
	}
	if missing != "" {
		warnings = append(warnings, missing)
	}
	item.Warning = strings.Join(warnings, "; ")
	return item, err
}

// repositoryOfWork answers the repository where the work starts, or, when a guess would be kept as a fact, what is missing.
func (w Workspace) repositoryOfWork(change StatusChange) (repository, missing string) {
	switch {
	case change.Status != statusInProgress || change.Repository != "":
		return change.Repository, ""
	case w.isInRepository() && (change.IsWhereTheWorkIs || change.Worktree == "" || w.hasWorktree(change.Worktree)):
		return w.identity(), ""
	case change.Worktree == "" || change.IsWhereTheWorkIs:
		return "", ""
	}
	return "", fmt.Sprintf("the item does not say the repository where the work starts, because git has no worktree %q of the one where this server started; "+
		`to say it, put the item back to pending and start it again with "repository"`, change.Worktree)
}

// hasWorktree asks git whether the worktree, by its name or its path relative to the main checkout, is of the repository where xp started.
func (w Workspace) hasWorktree(name string) bool {
	listed, err := runGit(w.workingDir, "worktree", "list", "--porcelain")
	if err != nil {
		return false
	}
	main := ""
	for line := range strings.Lines(listed) {
		folder, isFolder := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "worktree ")
		if !isFolder {
			continue
		}
		main = cmp.Or(main, folder)
		from, err := filepath.Rel(filepath.FromSlash(main), filepath.FromSlash(folder))
		if path.Base(folder) == name || err == nil && from == filepath.Clean(filepath.FromSlash(name)) {
			return true
		}
	}
	return false
}

// resumptionAround answers what else is in progress on this host when a bug or an insane item starts, or is closed after it started, for the person to come
// back to it, or nothing.
func resumptionAround(project records.Project, changed records.Item, status string) string {
	interrupts := status == statusInProgress || changed.Status == statusInProgress && status != statusPending
	if urgencyOf(changed.Type, changed.Priority, true) == notUrgent || !interrupts {
		return ""
	}
	here, _ := hostName()
	var others []string
	for _, item := range planOf(project).inOrder(allItems(project)) {
		if item.Status == statusInProgress && !item.IsBlocked() && item.Number != changed.Number && !isElsewhere(item.StartedOn, here) {
			others = append(others, fmt.Sprintf("%s %d, %q", item.Type, item.Number, TitleInWords(item.Title, item.IsToRefine())))
		}
	}
	if len(others) == 0 {
		return ""
	}
	when := "To be resumed, now that %s %d is closed: %s"
	if status == statusInProgress {
		when = "Interrupted, and to be resumed when %s %d is closed: %s"
	}
	return fmt.Sprintf(when, changed.Type, changed.Number, strings.Join(others, "; "))
}

func editsOfStatus(change StatusChange, at string) ([]records.Edit, error) {
	edits := []records.Edit{records.SetField("status", change.Status), records.SetField("updated_at", at),
		records.RemoveField("agent"), records.RemoveField("worktree"), records.RemoveField("branch")}
	switch change.Status {
	case statusPending:
		edits = append(edits, records.RemoveField("started_at"), records.RemoveField("started_on"), records.RemoveField("started_by"))
	case statusInProgress:
		host, err := hostName()
		if err != nil {
			return nil, err
		}
		edits = append(edits, records.SetField("started_at", at), records.SetField("started_on", host), records.RemoveField("started_by"))
		if change.By != "" {
			edits = append(edits, records.SetField("started_by", change.By))
		}
		if change.Agent != "" {
			edits = append(edits, records.SetField("agent", change.Agent))
		}
		if change.Worktree != "" {
			edits = append(edits, records.SetField("worktree", change.Worktree))
		}
		if change.Branch != "" {
			edits = append(edits, records.SetField("branch", change.Branch))
		}
	case statusDiscarded:
		edits = append(edits, records.RemoveField(blockedField), records.RemoveField(blockedAtField), records.SetField("closed_at", at), records.SetField("discard_reason", change.Reason))
	case statusDone:
		edits = append(edits, records.RemoveField(blockedField), records.RemoveField(blockedAtField), records.SetField("closed_at", at))
		if change.Findings != "" {
			edits = append(edits, records.SetSection(findingsField, change.Findings))
		}
		if change.Decisions != "" {
			edits = append(edits, editsOfDecisions(change.Decisions)...)
		}
		if change.Result != "" {
			edits = append(edits, records.SetSection(resultField, change.Result))
		}
	}
	return edits, nil
}

func inWords(numbers []int) string {
	return strings.Trim(strings.ReplaceAll(fmt.Sprint(numbers), " ", ", "), "[]")
}

// ArgumentError keeps the name of an argument apart from the rest of its message, so that the
// command line can name its own flag in its place.
type ArgumentError struct{ Before, Argument, After string }

func (e ArgumentError) Error() string {
	return e.Before + `the argument "` + e.Argument + `"` + e.After
}

func checkStatusChange(project records.Project, item records.Item, change StatusChange) error {
	if !slices.Contains(itemStatuses, change.Status) {
		return unknownStatus(item.Type, change.Status, itemStatuses)
	}
	if err := refuseIfClosed(item); err != nil {
		return err
	}
	startsOrEnds := change.Status == statusInProgress || change.Status == statusDone
	if startsOrEnds && item.IsToRefine() {
		return fmt.Errorf(`%s %d still needs refinement, so refine it first, and then take the mark away with xp edit --needs-refinement=false %[2]d, or change_item with "needs_refinement" false`,
			item.Type, item.Number)
	}
	if startsOrEnds && item.IsUnplanned() {
		only := map[string]string{statusInProgress: "starts", statusDone: "is concluded"}[change.Status]
		return fmt.Errorf("%s %d is in the backlog, and it %s only in an iteration; %s", item.Type, item.Number, only, howToPlan(item.Number))
	}
	if item.Status == statusInProgress && change.Status == statusInProgress {
		if who := whoHas(item); who != "" && !change.TakeOver {
			return AlreadyInProgress{fmt.Sprintf("%s %d is already in progress %s; %s", item.Type, item.Number, who, howToTakeOver(item.Number))}
		}
	} else if item.Status == change.Status {
		return fmt.Errorf("%s %d is already %s since %s", item.Type, item.Number, item.Status, LocalTime(item.UpdatedAt))
	}
	if change.Status == statusInProgress && item.IsBlocked() {
		return fmt.Errorf(`%s %d is blocked: %s; to start it, take the block away first, with the yes of the person: xp edit --blocked "" %[2]d, or change_item with "blocked" empty`,
			item.Type, item.Number, BlockInWords(item.Blocked, item.BlockedAt))
	}
	if change.TakeOver && change.Status != statusInProgress {
		return ArgumentError{Argument: "take_over", After: " applies only to the change to in_progress"}
	}
	if err := checkHolder(change); err != nil {
		return err
	}
	discards := change.Status == statusDiscarded
	if discards && change.Reason == "" {
		return ArgumentError{Before: "discarding a " + item.Type + " needs ", Argument: "reason"}
	}
	if !discards && change.Reason != "" {
		return ArgumentError{Argument: "reason", After: " applies only to a discard"}
	}
	if change.Code != "" && (item.Type != spikeType || change.Status != statusDone) {
		return ArgumentError{Argument: "code", After: " applies only to concluding a spike"}
	}
	if err := checkFindings(project, item, change); err != nil {
		return err
	}
	return checkOutcome(item, change)
}

func checkHolder(change StatusChange) error {
	if change.Status != statusInProgress {
		for _, given := range []struct{ name, value string }{{"agent", change.Agent}, {"worktree", change.Worktree}, {"branch", change.Branch}, {"repository", change.Repository}} {
			if given.value != "" {
				return ArgumentError{Argument: given.name, After: " applies only to the change to in_progress"}
			}
		}
	}
	if isOfThisMachine(change.Worktree) {
		return ArgumentError{Argument: "worktree", After: fmt.Sprintf(" is %q, a path of this machine alone, and the records go to others; "+
			"give its name, or its path relative to the main checkout, such as ../repo.worktrees/feature-a", change.Worktree)}
	}
	return nil
}

// A path of Windows may come from a program that runs on another system, as in WSL, so each is told on any.
func isOfThisMachine(path string) bool {
	return path != "" && strings.ContainsRune(`/\~`, rune(path[0])) || len(path) > 1 && path[1] == ':'
}

// BlockInWords answers, in one line, the reason of a block and, unless a person wrote it with no date, since when it is.
func BlockInWords(reason, at string) string {
	reason = strings.Join(strings.Fields(reason), " ")
	if at == "" {
		return reason
	}
	return reason + " (since " + LocalTime(at) + ")"
}

func checkFindings(project records.Project, item records.Item, change StatusChange) error {
	concludes := change.Status == statusDone
	switch {
	case item.Type == bugType && concludes:
		return checkRootCause(project, item, change)
	case item.Type == bugType && change.Findings != "":
		return onlyToDone(findingsField)
	case item.Type == spikeType && concludes && change.Findings == "":
		return ArgumentError{Before: "concluding a spike needs ", Argument: findingsField}
	case (item.Type != spikeType || !concludes) && change.Findings != "":
		return ArgumentError{Argument: findingsField, After: " applies only to concluding a spike or a bug"}
	}
	return nil
}

func checkRootCause(project records.Project, item records.Item, change StatusChange) error {
	if item.Findings != "" && change.Findings != "" {
		return wouldReplace(item, findingsField)
	}
	findings := cmp.Or(item.Findings, change.Findings)
	if project.HasRootCause(findings) {
		return nil
	}
	heading := strconv.Quote("### " + project.Settings.Sections[rootCauseField])
	const cause = ", what made it happen, apart from the symptom; one that was not proven is said as a hypothesis"
	if findings == "" {
		return ArgumentError{Before: "concluding a bug needs ", Argument: findingsField,
			After: ": the path followed, with what was ruled out and how, and then, under a heading " + heading + cause}
	}
	where := ""
	if item.Findings != "" {
		where = "; write it there, with change_item or xp edit"
	}
	return errors.New("concluding a bug needs the root cause in its findings, under a heading " + heading + cause + where)
}

func onlyToDone(name string) error {
	return ArgumentError{Argument: name, After: " applies only to the change to done; change the item to write it before"}
}

func checkOutcome(item records.Item, change StatusChange) error {
	if change.Status != statusDone {
		for name, given := range map[string]string{decisionsField: change.Decisions, resultField: change.Result} {
			if given != "" {
				return onlyToDone(name)
			}
		}
		return nil
	}
	if err := refuseNotMet(item); err != nil {
		return err
	}
	needs := "concluding a " + item.Type + " needs "
	if item.Result == "" && change.Result == "" {
		return ArgumentError{Before: needs, Argument: resultField, After: ": in a few lines, what came out, with permalinks as the only evidence"}
	}
	if item.Decisions == "" && change.Decisions == "" {
		return ArgumentError{Before: needs, Argument: decisionsField,
			After: ": each decision taken on the way, in a line or two, with its reason, or the word " + records.NoDecisions + " when there were none"}
	}
	if change.Result != "" && item.Result != "" {
		return wouldReplace(item, resultField)
	}
	if change.Decisions != "" && item.Decisions != "" && !isNone(item.Decisions) {
		return wouldReplace(item, decisionsField)
	}
	return nil
}

// wouldReplace refuses what may be only the last part of what was written on the way.
func wouldReplace(item records.Item, name string) error {
	return ArgumentError{Argument: name, After: fmt.Sprintf(" would replace what %s %d already has; leave it out to keep that, "+
		"or write it whole before, with change_item or xp edit", item.Type, item.Number)}
}

func refuseIfClosed(item records.Item) error {
	if item.Status == statusDone || item.Status == statusDiscarded {
		return fmt.Errorf("%s %d is %s since %s; a done or discarded %[1]s never changes again", item.Type, item.Number, item.Status, LocalTime(item.ClosedAt))
	}
	return nil
}
