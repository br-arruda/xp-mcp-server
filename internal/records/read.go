package records

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Read returns every record the paths name, also one whose file is broken: a field that could not
// be read is left empty, and Problems says why.
func Read(tree fs.FS, label string) (Project, error) {
	entries, err := fs.ReadDir(tree, label)
	if err != nil {
		return Project{}, err
	}
	project := ReadProject(tree, label)
	var items []Item
	for _, entry := range entries {
		folder := path.Join(label, entry.Name())
		itemType := TypeIn(folder + "/")
		switch {
		case !entry.IsDir() || entry.Name() != iterationsFolder && itemType == "":
			project.reportItemsOutside(tree, label, entry)
		case itemType == "":
			project.readIterations(tree, folder)
		default:
			items = append(items, project.readItems(tree, folder, itemType)...)
		}
	}
	project.putInPlace(items)
	project.reportRepeatedNumbers()
	project.findContradictions()
	project.findRepositoriesInside(tree)
	return project, nil
}

// ReadProject reads the file of the project alone, and none of its iterations.
func ReadProject(tree fs.FS, label string) Project {
	project := Project{Label: label, Path: ProjectPath(label), tree: tree}
	held := project.readRecord(tree, project.Path)
	project.Settings = settingsIn(held.fields)
	if held.untold != nil {
		project.Settings.Sections, project.untold = nil, held.untold
	}
	return project
}

func (p *Project) readIterations(tree fs.FS, folder string) {
	for _, entry := range p.namesIn(tree, folder) {
		number, isRight := numberIn(entry.Name(), iterationName, iterationFile)
		almost, isAlmost := numberAlmostIn(entry.Name(), almostIteration)
		if entry.IsDir() || !isRight && !isAlmost {
			p.reportItemsOutside(tree, folder, entry)
			continue
		}
		file := path.Join(folder, entry.Name())
		if !isRight {
			number = almost
			p.reportName(file, iterationFile(number), iterationPath(p.Label, number))
		}
		p.Iterations = append(p.Iterations, p.readIteration(tree, file, number))
	}
}

func (p *Project) namesIn(tree fs.FS, folder string) []fs.DirEntry {
	entries, err := fs.ReadDir(tree, folder)
	if err != nil {
		p.Problems = append(p.Problems, Problem{Path: folder, Text: err.Error()})
	}
	return entries
}

func (p *Project) readIteration(tree fs.FS, file string, number int) Iteration {
	held := p.readRecord(tree, file)
	return Iteration{
		Path: file, Number: number, Title: held.title, Status: held.fields["status"],
		CreatedAt: held.fields["created_at"], UpdatedAt: held.fields["updated_at"], ClosedAt: held.fields["closed_at"],
		Ending: held.fields["ending"], Reason: held.fields["reason"],
	}
}

func (p *Project) readItems(tree fs.FS, folder, itemType string) []Item {
	var items []Item
	for _, entry := range p.namesIn(tree, folder) {
		if named, number, isItem := itemNamed(entry.Name(), entry.IsDir()); isItem && named == itemType {
			p.taken = append(p.taken, number)
			file := itemPath(p.Label, itemType, number)
			items = append(items, p.readRecord(tree, file).item(file, itemType, number))
		} else if right, number := itemAlmostNamed(tree, folder, entry); !isItem && right != "" && TypeAt(entry.Name()) == itemType {
			p.taken = append(p.taken, number)
			name, _, _ := strings.Cut(right, "/")
			p.reportName(path.Join(folder, entry.Name()), right, name)
		} else {
			p.reportItemsOutside(tree, folder, entry)
		}
	}
	return items
}

// putInPlace gives each item to its iteration, or to the backlog. One that names an iteration with no file is in it all the
// same, so that nobody takes it for one that was never planned.
func (p *Project) putInPlace(items []Item) {
	slices.SortStableFunc(items, func(a, b Item) int { return cmp.Compare(a.Number, b.Number) })
	// Of two with one number, the one with the right name is the first, and the other is the repeated.
	slices.SortStableFunc(p.Iterations, func(a, b Iteration) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(len(RecordOf(b.Path)), len(RecordOf(a.Path))))
	})
	for _, item := range items {
		if item.Iteration == 0 {
			p.Backlog = append(p.Backlog, item)
			continue
		}
		at, isThere := slices.BinarySearchFunc(p.Iterations, item.Iteration, func(iteration Iteration, number int) int { return cmp.Compare(iteration.Number, number) })
		if !isThere {
			file := iterationPath(p.Label, item.Iteration)
			p.Iterations = slices.Insert(p.Iterations, at, Iteration{Path: file, Number: item.Iteration})
			p.Problems = append(p.Problems, Problem{Path: file, IsMissing: true, Text: fmt.Sprintf(
				"the file does not exist, and %s says that it is in iteration %d; write there the number of another iteration, or take the field %q out for the backlog",
				item.Path, item.Iteration, iterationField)})
		}
		p.Iterations[at].Items = append(p.Iterations[at].Items, item)
	}
}

// ItemWith answers the item as it would be read if its file had this content.
func (p Project) ItemWith(item Item, content []byte) Item {
	held, _ := inspect(item.Path, content, p.Settings.Sections)
	return held.item(item.Path, item.Type, item.Number)
}

// SettingsWith answers the settings as they would be read if the file of the project had this content.
func (p Project) SettingsWith(content []byte) Settings {
	held, _ := inspect(p.Path, content, p.Settings.Sections)
	return settingsIn(held.fields)
}

// ProblemsWith answers what would be wrong in a file if it had this content.
func (p Project) ProblemsWith(file string, content []byte) []Problem {
	_, problems := inspect(file, content, p.Settings.Sections)
	return problems
}

func (held contents) item(file, itemType string, number int) Item {
	return Item{
		Path: file, Type: itemType, Number: number, Iteration: wholeNumber(held.fields[iterationField]),
		Title: held.title, Status: held.fields["status"],
		Points: wholeNumber(held.fields["points"]), TimeBox: held.fields["time_box"], Code: held.fields[code],
		Priority: held.fields["priority"], DependsOn: held.dependsOn, NeedsRefinement: held.fields[needsRefinement] == isTrue,
		CreatedAt: held.fields["created_at"], UpdatedAt: held.fields["updated_at"],
		StartedAt: held.fields["started_at"], StartedOn: held.fields["started_on"], StartedBy: held.fields["started_by"],
		Holder:  Holder{Agent: held.fields["agent"], Worktree: held.fields["worktree"], Branch: held.fields["branch"]},
		Blocked: held.fields[blocked], BlockedAt: held.fields["blocked_at"], ClosedAt: held.fields["closed_at"],
		DiscardReason: held.fields["discard_reason"], StatusBeforeDeletion: held.fields["status_before_deletion"],
		DeletedAt: held.fields["deleted_at"], Origin: held.fields["origin"], Tags: held.tags, Repositories: held.repositories,
		AcceptanceCriteria: held.sections[acceptanceCriteria], Evidence: held.sections[evidence], Uncertainties: held.sections[uncertainties],
		Findings: held.sections[findings], Decisions: cmp.Or(held.sections[decisions], held.fields[decisions]), Result: held.sections[result],
		closedAtIsWrong: held.wrong["closed_at"], iterationIsUntold: held.untold != nil || held.wrong[iterationField], repeated: held.repeated,
	}
}

func wholeNumber(text string) int {
	number, _ := strconv.Atoi(text)
	return number
}

func (p *Project) readRecord(tree fs.FS, file string) contents {
	content, err := fs.ReadFile(tree, file)
	if err != nil {
		problem := Problem{Path: file, Text: err.Error()}
		if errors.Is(err, fs.ErrNotExist) {
			problem.IsMissing = true
			problem.Text = "the file does not exist; create it, or move the folder, with all that is in it, out of the records"
		}
		if errors.Is(err, fs.ErrNotExist) && path.Base(file) == projectFile {
			problem.Text = "the file does not exist; create it, with two lines --- and, between them, the settings that are not the usual ones"
		}
		p.Problems = append(p.Problems, problem)
		return contents{untold: &problem}
	}
	held, problems := inspect(file, content, p.Settings.Sections)
	p.Problems = append(p.Problems, problems...)
	return held
}

func (p *Project) reportItemsOutside(tree fs.FS, folder string, entry fs.DirEntry) {
	place := path.Join(folder, entry.Name())
	if itemType, number, isItem := itemNamed(entry.Name(), entry.IsDir()); isItem {
		p.taken = append(p.taken, number)
		p.Problems = append(p.Problems, Problem{Path: place, Record: entry.Name(), Text: fmt.Sprintf(
			"a %s outside the folder of its type is not read; move it into %s", itemType, path.Join(p.Label, folders[itemType]))})
		return
	}
	if !entry.IsDir() {
		return
	}
	for _, inside := range p.namesIn(tree, place) {
		p.reportItemsOutside(tree, place, inside)
	}
}

func (p *Project) reportName(file, right, record string) {
	p.Problems = append(p.Problems, Problem{Path: file, Record: record, Text: fmt.Sprintf(
		"the name is almost the one of a record; rename it to %s, or to a name that does not look like one if it is not a record", right)})
}

func (p *Project) reportRepeatedNumbers() {
	iterations, items := map[int]string{}, map[int]string{}
	for _, iteration := range p.Iterations {
		p.reportRepeated(iterations, iteration.Number, iteration.Path)
		for _, item := range iteration.Items {
			p.reportRepeated(items, item.Number, item.Path)
		}
	}
	for _, item := range p.Backlog {
		p.reportRepeated(items, item.Number, item.Path)
	}
}

func (p *Project) reportRepeated(seen map[int]string, number int, file string) {
	if first, repeated := seen[number]; repeated {
		p.Problems = append(p.Problems, Problem{Path: file, Text: fmt.Sprintf("the number %d is also the number of %s; give another to one of them", number, first)})
		return
	}
	seen[number] = file
}

// ToCorrect answers all that a person has to be shown, also what refuses no write.
func (p Project) ToCorrect() []Problem {
	return slices.Concat(p.Problems, p.Contradictions)
}

func (p *Project) findContradictions() {
	for _, iteration := range p.Iterations {
		for _, item := range iteration.Items {
			if IsOpen(item.Status) && iteration.Status == "closed" {
				move := " or"
				if item.Status == "in_progress" {
					move = ", or put it back to pending and then"
				}
				p.contradicts(item, "the %s is %s, but iteration %d is closed; finish it, discard it%s move it to an open iteration, "+
					"or open the iteration again in its file", item.Type, item.Status, iteration.Number, move)
			}
			if item.Status == "discarded" && iteration.Status == "closed" && iteration.Ending == "finished" {
				p.contradicts(item, "the %s is discarded, but iteration %d ended as finished; write ending: ended, and a reason, in the file of the iteration",
					item.Type, iteration.Number)
			}
		}
	}
	for _, item := range p.Items() {
		if item.Status == "done" && item.ClosedAt == "" && !item.closedAtIsWrong {
			p.contradicts(item, "the %s is done, but has no date in the field %q; write when it was done, such as 2026-01-31", item.Type, "closed_at")
		}
	}
	for _, item := range p.Backlog {
		switch {
		case item.Status == "in_progress":
			p.contradicts(item, "the %s is in_progress, but is in no iteration; move it to an open iteration, or put it back to pending", item.Type)
		case item.Status == "done":
			p.contradicts(item, "the %s is done, but is in no iteration; another host may have taken it to the backlog meanwhile; "+
				"write in the field %q the iteration where it was done, such as 1", item.Type, iterationField)
		case item.Status == "pending" && item.Priority == insane:
			p.contradicts(item, "the %s is insane, but is in no iteration; move it to an open iteration, or give it another priority", item.Type)
		}
	}
}

// Git commits nothing new of a folder that has a .git of its own, and says nothing.
func (p *Project) findRepositoriesInside(tree fs.FS) {
	for _, item := range p.Items() {
		if item.Type != spike || item.Status == "deleted" {
			continue
		}
		folder := path.Dir(item.Path)
		_ = fs.WalkDir(tree, folder, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.Name() != ".git" {
				return err
			}
			p.contradicts(item, "%s makes a git repository of its own among the records, so what is beside it is not committed and goes to no remote; "+
				"remove that .git, and the next write of xp commits it", strings.TrimPrefix(file, folder+"/"))
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
	}
}

func (p *Project) contradicts(item Item, format string, values ...any) {
	p.Contradictions = append(p.Contradictions, Problem{Path: item.Path, Text: fmt.Sprintf(format, values...)})
}
