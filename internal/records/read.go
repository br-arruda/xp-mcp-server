package records

import (
	"cmp"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v4"
)

const (
	acceptanceCriteria = "acceptance_criteria"
	uncertainties      = "uncertainties"
	findings           = "findings"
)

var englishSections = map[string]string{
	acceptanceCriteria: "Acceptance criteria",
	uncertainties:      "Uncertainties",
	findings:           "Findings",
}

type contents struct {
	fields   map[string]string
	sections map[string]string
}

// Read returns every record the paths name, also one whose file is broken: a field that could not
// be read is left empty, and Problems says why.
func Read(tree fs.FS, label string) (Project, error) {
	entries, err := fs.ReadDir(tree, label)
	if err != nil {
		return Project{}, err
	}
	project := Project{Label: label, Path: path.Join(label, projectFile)}
	project.Settings.Sections = maps.Clone(englishSections)
	project.Settings = settingsIn(project.readRecord(tree, project.Path).fields)
	for _, entry := range entries {
		if number, isIteration := numberIn(entry.Name(), iterationName, iterationFolder); isIteration && entry.IsDir() {
			project.Iterations = append(project.Iterations, project.readIteration(tree, path.Join(label, entry.Name()), number))
		}
	}
	slices.SortStableFunc(project.Iterations, func(a, b Iteration) int { return cmp.Compare(a.Number, b.Number) })
	return project, nil
}

func (p *Project) readIteration(tree fs.FS, folder string, number int) Iteration {
	file := path.Join(folder, iterationFile)
	fields := p.readRecord(tree, file).fields
	iteration := Iteration{
		Path: file, Number: number, Title: fields["title"], Status: fields["status"],
		CreatedAt: fields["created_at"], UpdatedAt: fields["updated_at"], ClosedAt: fields["closed_at"],
		Ending: fields["ending"], Reason: fields["reason"],
	}
	entries, err := fs.ReadDir(tree, folder)
	if err != nil {
		p.Problems = append(p.Problems, Problem{Path: folder, Text: err.Error()})
	}
	for _, entry := range entries {
		if itemType, itemNumber, isItem := itemNamed(entry.Name(), entry.IsDir()); isItem {
			iteration.Items = append(iteration.Items, p.readItem(tree, folder, itemType, itemNumber, number))
		}
	}
	slices.SortStableFunc(iteration.Items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Number, b.Number))
	})
	return iteration
}

func (p *Project) readItem(tree fs.FS, folder, itemType string, number, iteration int) Item {
	file := itemPath(folder, itemType, number)
	held := p.readRecord(tree, file)
	return Item{
		Path: file, Type: itemType, Number: number, Iteration: iteration,
		Title: held.fields["title"], Status: held.fields["status"],
		Position: wholeNumber(held.fields["position"]), Points: wholeNumber(held.fields["points"]), TimeBox: held.fields["time_box"],
		CreatedAt: held.fields["created_at"], UpdatedAt: held.fields["updated_at"],
		StartedAt: held.fields["started_at"], StartedBy: held.fields["started_by"], ClosedAt: held.fields["closed_at"],
		DiscardReason: held.fields["discard_reason"], Origin: held.fields["origin"], Theme: held.fields["theme"],
		AcceptanceCriteria: held.sections[acceptanceCriteria], Uncertainties: held.sections[uncertainties],
		Findings: held.sections[findings],
	}
}

func itemPath(folder, itemType string, number int) string {
	if itemType == spike {
		return path.Join(folder, itemName(itemType, number), spikeFile)
	}
	return path.Join(folder, itemName(itemType, number))
}

func wholeNumber(text string) int {
	number, _ := strconv.Atoi(text)
	return number
}

func (p *Project) readRecord(tree fs.FS, file string) contents {
	content, err := fs.ReadFile(tree, file)
	if err != nil {
		p.Problems = append(p.Problems, Problem{Path: file, Text: err.Error()})
		return contents{}
	}
	held, problems := p.inspect(file, content)
	p.Problems = append(p.Problems, problems...)
	return held
}

func (p *Project) inspect(file string, content []byte) (contents, []Problem) {
	held := contents{fields: map[string]string{}, sections: map[string]string{}}
	d, err := open(content)
	if err != nil {
		return held, []Problem{{Path: file, Text: err.Error()}}
	}
	collect(d.fields, "", held.fields)
	for _, s := range d.sections() {
		for id, name := range p.Settings.Sections {
			if s.isNamed(name) {
				held.sections[id] = d.read(s)
			}
		}
	}
	return held, nil
}

func collect(mapping *yaml.Node, prefix string, fields map[string]string) {
	for n := 0; n+1 < len(mapping.Content); n += 2 {
		name, value := prefix+mapping.Content[n].Value, mapping.Content[n+1]
		if value.Kind == yaml.MappingNode {
			collect(value, name+".", fields)
			continue
		}
		fields[name] = value.Value
	}
}
