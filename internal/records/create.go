package records

import (
	"errors"
	"fmt"
	"path"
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

func NewProject(label, repository string) (File, error) {
	return Project{Label: label}.create(ProjectPath(label), []given{{"repository", repository}})
}

func (p Project) NewIteration(asked NewIteration) (File, error) {
	last := 0
	for _, iteration := range p.Iterations {
		last = max(last, iteration.Number)
	}
	return p.create(path.Join(p.Label, iterationFolder(last+1), iterationFile), []given{
		{"title", asked.Title}, {"status", "open"}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
	})
}

func (p Project) NewStory(asked NewStory) (File, error) {
	points := ""
	if asked.Points != 0 {
		points = strconv.Itoa(asked.Points)
	}
	return p.createItem(story, asked.Iteration, asked.NeedsRefinement, []given{
		{"title", asked.Title}, {"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"points", points}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, given{acceptanceCriteria, asked.AcceptanceCriteria})
}

func (p Project) NewSpike(asked NewSpike) (File, error) {
	return p.createItem(spike, asked.Iteration, asked.NeedsRefinement, []given{
		{"title", asked.Title}, {"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"time_box", asked.TimeBox}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, given{uncertainties, asked.Uncertainties})
}

func (p Project) NewBug(asked NewBug) (File, error) {
	texts := []given{{evidence, asked.Evidence}}
	if asked.AcceptanceCriteria != "" {
		texts = append(texts, given{acceptanceCriteria, asked.AcceptanceCriteria})
	}
	return p.createItem(bug, asked.Iteration, asked.NeedsRefinement, []given{
		{"title", asked.Title}, {"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {tagsField, listedTags(asked.Tags)},
	}, texts...)
}

func (p Project) createItem(itemType string, iteration int, isToRefine bool, fields []given, texts ...given) (File, error) {
	file, err := p.ItemFile(iteration, itemType, p.lastItem()+1)
	if err != nil {
		return File{}, err
	}
	if iteration == 0 || isToRefine {
		texts = slices.DeleteFunc(texts, func(text given) bool { return text.text == "" })
	}
	fields = slices.Insert(fields, 1, given{"status", "pending"})
	if isToRefine {
		fields = slices.Insert(fields, 2, given{needsRefinement, isTrue})
	}
	return p.create(file, fields, texts...)
}

// ItemFile answers where the file of an item with this number goes, in an iteration or, with 0, in the backlog.
func (p Project) ItemFile(iteration int, itemType string, number int) (string, error) {
	if iteration == 0 {
		return itemPath(path.Join(p.Label, Backlog), itemType, number), nil
	}
	home, err := p.iteration(iteration)
	if err != nil {
		return "", err
	}
	return itemPath(path.Dir(home.Path), itemType, number), nil
}

func (p Project) iteration(number int) (Iteration, error) {
	for _, iteration := range p.Iterations {
		if iteration.Number == number {
			return iteration, nil
		}
	}
	return Iteration{}, fmt.Errorf("iteration %d does not exist in project %q", number, p.Label)
}

func (p Project) create(file string, fields []given, texts ...given) (File, error) {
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
// in it, with the lines that the person wrote.
func (p Project) NewItemFile(file string, content []byte, at string) ([]byte, []Problem) {
	given, broken := open(content, schemaOf(file).headings(p.Settings.Sections))
	if broken != nil {
		broken.Path = file
		return nil, []Problem{*broken}
	}
	written, err := p.Change(file, content, SetField("status", "pending"), SetField("created_at", at), SetField("updated_at", at))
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
