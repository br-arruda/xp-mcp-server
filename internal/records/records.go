// Package records reads and writes the records of a project as markdown files with YAML on top.
package records

type Project struct {
	Label      string
	Path       string
	Settings   Settings
	Iterations []Iteration
	Problems   []Problem
}

type Settings struct {
	Language Language
	Storage  map[string]Destination
	Sections map[string]string
}

type Language struct {
	Mode     string `yaml:"mode"`
	Language string `yaml:"language,omitempty"`
}

type Destination struct {
	Storage string `yaml:"storage"`
	Path    string `yaml:"path"`
}

type Iteration struct {
	Path      string
	Number    int
	Title     string
	Status    string
	CreatedAt string
	UpdatedAt string
	ClosedAt  string
	Ending    string
	Reason    string
	Items     []Item
}

type Item struct {
	Path               string
	Type               string
	Number             int
	Iteration          int
	Title              string
	Status             string
	Position           int
	Points             int
	TimeBox            string
	CreatedAt          string
	UpdatedAt          string
	StartedAt          string
	StartedBy          string
	ClosedAt           string
	DiscardReason      string
	Origin             string
	Theme              string
	AcceptanceCriteria string
	Uncertainties      string
	Findings           string
}

type Problem struct {
	Path string
	Line int
	Text string
}
