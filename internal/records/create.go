package records

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type File struct {
	Path    string
	Content []byte
	// Nil leaves it as it is, and a new file is not.
	Executable *bool
}

type NewIteration struct {
	Title     string
	CreatedAt string
}

type NewStory struct {
	// With 0 it goes to the backlog, and so do the others.
	Iteration          int
	Title              string
	Points             int
	Priority           string
	DependsOn          []int
	Origin             string
	Tags               []string
	NeedsRefinement    bool
	CreatedAt          string
	AcceptanceCriteria string
}

type NewSpike struct {
	Iteration       int
	Title           string
	TimeBox         string
	Priority        string
	DependsOn       []int
	Origin          string
	Tags            []string
	NeedsRefinement bool
	CreatedAt       string
	Uncertainties   string
}

type NewBug struct {
	Iteration       int
	Title           string
	Priority        string
	DependsOn       []int
	Origin          string
	Tags            []string
	NeedsRefinement bool
	CreatedAt       string
	Evidence        string
	// With none, the bug has no such section.
	AcceptanceCriteria string
}

type given struct{ name, text string }

func NewProject(label, repository string, storage map[string]Destination) (File, error) {
	project := Project{Label: label}
	file, err := project.create(ProjectPath(label), "", []given{{"repository", repository}})
	if err != nil || len(storage) == 0 {
		return file, err
	}
	file.Content, err = project.Change(file.Path, file.Content, SetField("storage", storage))
	return file, err
}

func (p Project) NewIteration(asked NewIteration) (File, error) {
	last := 0
	for _, iteration := range p.Iterations {
		last = max(last, iteration.Number)
	}
	return p.create(iterationPath(p.Label, last+1), asked.Title, []given{
		{"status", "open"}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
	})
}

func (p Project) NewStory(asked NewStory) (File, error) {
	points := ""
	if asked.Points != 0 {
		points = strconv.Itoa(asked.Points)
	}
	return p.createItem(story, asked.Title, asked.Iteration, asked.NeedsRefinement, []given{
		{"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"points", points}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, given{acceptanceCriteria, asked.AcceptanceCriteria})
}

func (p Project) NewSpike(asked NewSpike) (File, error) {
	return p.createItem(spike, asked.Title, asked.Iteration, asked.NeedsRefinement, []given{
		{"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"time_box", asked.TimeBox}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, given{uncertainties, asked.Uncertainties})
}

func (p Project) NewBug(asked NewBug) (File, error) {
	texts := []given{{evidence, asked.Evidence}}
	if asked.AcceptanceCriteria != "" {
		texts = append(texts, given{acceptanceCriteria, asked.AcceptanceCriteria})
	}
	return p.createItem(bug, asked.Title, asked.Iteration, asked.NeedsRefinement, []given{
		{"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, texts...)
}

func (p Project) createItem(itemType, title string, iteration int, isToRefine bool, fields []given, texts ...given) (File, error) {
	head := []given{{"status", "pending"}}
	if iteration != 0 {
		if !slices.ContainsFunc(p.Iterations, func(held Iteration) bool { return held.Number == iteration }) {
			return File{}, fmt.Errorf("iteration %d does not exist in project %q", iteration, p.Label)
		}
		head = append(head, given{iterationField, strconv.Itoa(iteration)})
	}
	if iteration == 0 || isToRefine {
		texts = slices.DeleteFunc(texts, func(text given) bool { return text.text == "" })
	}
	if isToRefine {
		head = append(head, given{needsRefinement, isTrue})
	}
	return p.create(p.ItemFile(itemType, p.lastItem()+1), title, append(head, fields...), texts...)
}

// ItemFile answers where the file of an item with this number goes.
func (p Project) ItemFile(itemType string, number int) string {
	return itemPath(p.Label, itemType, number)
}

func (p Project) create(file, title string, fields []given, texts ...given) (File, error) {
	if len(texts) > 0 && p.untold != nil {
		return File{}, p.sectionsUnknown()
	}
	accepted := schemaOf(file).fields
	var out strings.Builder
	out.WriteString(mark + "\n")
	for _, value := range fields {
		if value.text == "" {
			continue
		}
		f, _ := fieldNamed(accepted, value.name)
		written, err := f.write(value.text, false)
		if err != nil {
			return File{}, err
		}
		fmt.Fprintf(&out, "%s: %s\n", value.name, written)
	}
	out.WriteString(mark + "\n")
	if title != "" {
		heading, err := headingOf(title)
		if err != nil {
			return File{}, err
		}
		out.WriteString(heading + "\n")
	}
	for n, text := range texts {
		texts[n].text = textToWrite(text.name, text.text)
		fmt.Fprintf(&out, "\n## %s\n\n%s\n", p.Settings.Sections[text.name], texts[n].text)
	}
	content := []byte(out.String())
	if err := p.refuse(file, content, nil, texts); err != nil {
		return File{}, err
	}
	return File{Path: file, Content: content}, nil
}

func (p Project) sectionsUnknown() Problem {
	problem := *p.untold
	problem.Text += "; until then xp does not know the names of the sections, and writes no text of one"
	return problem
}

// A problem the file already had does not stop a change, or a person could not correct one thing
// at a time.
func (p Project) refuse(file string, content []byte, before []Problem, texts []given) error {
	held, problems := inspect(file, content, p.Settings.Sections)
	for _, text := range texts {
		wanted := text.text
		if wanted != "" && (len(outlineOf(splitLines(wanted), 0).problems()) > 0 || held.sections[text.name] != wanted) {
			return Problem{Path: file, Text: fmt.Sprintf("the text of the section %q cannot be written: "+
				"it has a heading of level 2, which starts another section, or a block, such as a code fence, that does not close; use headings of level 3",
				"## "+p.Settings.Sections[text.name])}
		}
		if text.name == acceptanceCriteria {
			if odd := oddMarks(wanted); len(odd) > 0 {
				odd[0].Path = file
				return odd[0]
			}
		}
	}
	var refusals []error
	for _, problem := range problems {
		if !slices.ContainsFunc(before, func(old Problem) bool { return old.Text == problem.Text }) {
			refusals = append(refusals, problem)
		}
	}
	return errors.Join(refusals...)
}

// NewItemFile answers the file that a person wrote for a new item with what xp writes in it, and what is wrong
// in it, with the lines that the person wrote. It is of the iteration given when it says none.
func (p Project) NewItemFile(file string, iteration int, content []byte, at string) ([]byte, []Problem) {
	given, broken := open(content, schemaOf(file).headings(p.Settings.Sections))
	if broken != nil {
		broken.Path = file
		return nil, []Problem{*broken}
	}
	edits := []Edit{SetField("status", "pending"), SetField("created_at", at), SetField("updated_at", at)}
	if iteration != 0 && given.valueOf(iterationField).Value == "" {
		edits = append(edits, SetIteration(iteration))
	}
	written, err := p.Change(file, content, edits...)
	if err != nil {
		return nil, []Problem{{Path: file, Text: err.Error()}}
	}
	problems := p.ProblemsWith(file, written)
	added := len(splitLines(string(written))) - len(given.lines)
	for n := range problems {
		if problems[n].Line > given.closing+added {
			problems[n].Line -= added
		}
	}
	// Only a file with nothing to correct, for the tags on one line would move the lines of what the person is told.
	if held, _ := inspect(file, written, p.Settings.Sections); len(problems) == 0 && len(held.tags) > 0 {
		if tagged, err := p.Change(file, written, SetField(tagsField, held.tags)); err == nil {
			written = tagged
		}
	}
	return written, problems
}
