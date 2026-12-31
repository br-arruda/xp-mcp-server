// Package records reads and writes the records of a project as markdown files with YAML on top.
package records

import (
	"fmt"
	"io/fs"
	"path"
)

type Project struct {
	Label      string
	Path       string
	Settings   Settings
	Iterations []Iteration
	// The items that are in no iteration.
	Backlog  []Item
	Problems []Problem
	// What the files say one against the other, or a record against itself, when all of it could be read: it
	// is shown as the problems are, and refuses no write, for the write may be what corrects it.
	Contradictions []Problem

	// The numbers of the items, also of the names that are almost right, whose numbers would come back when corrected.
	taken  []int
	untold *Problem
	// Where it was read from, which may not be the folder.
	tree fs.FS
}

// Items answers every item, the ones of the iterations first.
func (p Project) Items() []Item {
	var items []Item
	for _, iteration := range p.Iterations {
		items = append(items, iteration.Items...)
	}
	return append(items, p.Backlog...)
}

// Content answers a file as it was where the project was read.
func (p Project) Content(file string) ([]byte, error) { return fs.ReadFile(p.tree, file) }

// HasFileBeside looks in the whole folder of the file, where the project was read.
func (p Project) HasFileBeside(file string) bool {
	found := false
	_ = fs.WalkDir(p.tree, path.Dir(file), func(other string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || other == file {
			return err
		}
		found = true
		return fs.SkipAll
	})
	return found
}

type Settings struct {
	// The host, the organization and the name of the repository; empty when project.md does not say it.
	Repository string
	Language   Language
	Storage    map[string]Destination
	Worktrees  string
	Visibility string
	Citations  string
	// It is nil when project.md does not tell the names, and then no section of a record is read.
	Sections map[string]string
}

type Language struct {
	Mode     string `yaml:"mode"`
	Language string `yaml:"language,omitempty"`
}

type Destination struct {
	Storage string `yaml:"storage"`
	Path    string `yaml:"path,omitempty"`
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

// Holder is who has an item in progress besides the host, as far as somebody said it.
type Holder struct {
	Agent string `json:"agent,omitempty"`
	// A name or a path relative to the main checkout, because the records go to other hosts.
	Worktree string `json:"worktree,omitempty"`
	Branch   string `json:"branch,omitempty"`
}

type Item struct {
	Path   string
	Type   string
	Number int
	// It is 0 in the backlog.
	Iteration int
	Title     string
	Status    string
	Points    int
	// It is empty when the file does not say it, which is the same as normal.
	Priority  string
	DependsOn []int
	// Who refines it takes the mark away.
	NeedsRefinement bool
	TimeBox         string
	// As ParseCode reads it.
	Code      string
	CreatedAt string
	UpdatedAt string
	StartedAt string
	StartedOn string
	StartedBy string
	Holder
	// What it waits for outside the records, and since when.
	Blocked       string
	BlockedAt     string
	ClosedAt      string
	DiscardReason string
	// Both are of a deleted item alone.
	StatusBeforeDeletion string
	DeletedAt            string
	Origin               string
	// In lower case, each once.
	Tags []string
	// Those that the item touches, each as the host, the organization and the name, such as git.example.com/acme/shop.
	Repositories       []string
	AcceptanceCriteria string
	Evidence           string
	Uncertainties      string
	Findings           string
	// NoDecisions when somebody said that there were none, and nothing when nobody said.
	Decisions string
	Result    string

	closedAtIsWrong   bool
	iterationIsUntold bool
	// As contents has it.
	repeated int
}

// IsUnplanned answers whether the item is in the backlog, and so in no iteration.
func (i Item) IsUnplanned() bool { return i.Iteration == 0 }

// IsIterationUntold answers whether the file, which cannot be read whole, may be of an item of any iteration.
func (i Item) IsIterationUntold() bool { return i.iterationIsUntold }

// IsToRefine is of what is open alone: an item discarded with the mark keeps it, because it may lack what the others need.
func (i Item) IsToRefine() bool { return i.IsOpen() && i.NeedsRefinement }

type Problem struct {
	Path string
	Line int
	Text string
	// Record is the one, as RecordOf names it, that a file out of its place or with almost its name
	// may stand for.
	Record string
	// The folder of the record is there, and its file is not.
	IsMissing bool
}

func (p Problem) Error() string {
	if p.Line == 0 {
		return p.Path + ": " + p.Text
	}
	return fmt.Sprintf("%s:%d: %s", p.Path, p.Line, p.Text)
}
