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
}

type NewIteration struct {
	Title     string
	CreatedAt string
}

type NewStory struct {
	Iteration          int
	Title              string
	Points             int
	Priority           string
	DependsOn          []int
	Origin             string
	Theme              string
	CreatedAt          string
	AcceptanceCriteria string
}

type NewSpike struct {
	Iteration     int
	Title         string
	TimeBox       string
	Priority      string
	DependsOn     []int
	Origin        string
	Theme         string
	CreatedAt     string
	Uncertainties string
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
	return p.createItem(story, asked.Iteration, []given{
		{"title", asked.Title}, {"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"points", points}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {"theme", asked.Theme},
	}, given{acceptanceCriteria, asked.AcceptanceCriteria})
}

func (p Project) NewSpike(asked NewSpike) (File, error) {
	return p.createItem(spike, asked.Iteration, []given{
		{"title", asked.Title}, {"priority", asked.Priority}, {dependsOn, listed(asked.DependsOn)}, {"time_box", asked.TimeBox}, {"created_at", asked.CreatedAt}, {"updated_at", asked.CreatedAt},
		{"origin", asked.Origin}, {"theme", asked.Theme},
	}, given{uncertainties, asked.Uncertainties})
}

func (p Project) createItem(itemType string, iteration int, fields []given, text given) (File, error) {
	home, err := p.iteration(iteration)
	if err != nil {
		return File{}, err
	}
	last := 0
	for _, item := range home.Items {
		last = max(last, item.Position)
	}
	position := strconv.Itoa(last + 1)
	if slices.ContainsFunc(home.Items, func(item Item) bool { return item.Position == 0 }) {
		position = ""
	}
	fields = slices.Insert(fields, 1, given{"status", "pending"}, given{"position", position})
	return p.create(itemPath(path.Dir(home.Path), itemType, p.lastItem+1), fields, text)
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
	for _, text := range texts {
		fmt.Fprintf(&out, "\n## %s\n\n%s\n", p.Settings.Sections[text.name], withoutEmptyLinesAround(text.text))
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
		wanted := withoutEmptyLinesAround(text.text)
		if wanted != "" && (len(outlineOf(splitLines(wanted), 0).problems()) > 0 || held.sections[text.name] != wanted) {
			return Problem{Path: file, Text: fmt.Sprintf("the text of the section %q cannot be written: "+
				"it has a heading of level 2, which starts another section, or a block, such as a code fence, that does not close; use headings of level 3",
				"## "+p.Settings.Sections[text.name])}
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
