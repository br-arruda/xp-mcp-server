package records

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	story = "story"
	spike = "spike"
	bug   = "bug"

	projectFile = "project.md"
	spikeFile   = "README.md"
	// The folder of a project where its iterations are.
	iterationsFolder = "iterations"

	// Backlog names, in what a person gives and is answered, the place of the items that are in no iteration.
	Backlog = "backlog"
)

var (
	iterationName = regexp.MustCompile(`^(\d{2,9})\.md$`)
	storyName     = regexp.MustCompile(`^S(\d{3,9})\.md$`)
	bugName       = regexp.MustCompile(`^B(\d{3,9})\.md$`)
	spikeName     = regexp.MustCompile(`^K(\d{3,9})$`)

	almostIteration = regexp.MustCompile(`^(?i:(?:it|iteration)?[-_ ]?(\d{1,9})(?:[-_ ].*)?\.md)$`)
	// A short number after a small letter is left out: notes are named s3.md or k8s.md.
	almostItem = regexp.MustCompile(`^([SKBskb])[-_ ]?(\d{2,9})(?:\D.*)?$|^([SKB])[-_ ]?(\d)(?:[-_ .].*)?$`)
)

// The path of a record starts below it.
const ProjectsFolder = "projects"

func ProjectPath(label string) string {
	return path.Join(label, projectFile)
}

func iterationFile(number int) string {
	return fmt.Sprintf("%02d.md", number)
}

func iterationPath(label string, number int) string {
	return path.Join(label, iterationsFolder, iterationFile(number))
}

// It has, by the type of an item, the folder of the project where its items are.
var folders = map[string]string{story: "stories", spike: "spikes", bug: "bugs"}

// TypeIn answers the type of the items of the folder where a file is, from its path in the folder that holds the
// projects, or nothing.
func TypeIn(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) < 3 {
		return ""
	}
	for itemType, folder := range folders {
		if parts[1] == folder {
			return itemType
		}
	}
	return ""
}

// It has, by the type of an item, the letter that its name starts with.
var letters = map[string]string{story: "S", spike: "K", bug: "B"}

// LetterOf answers the letter that the names of the items of a type start with.
func LetterOf(itemType string) string { return letters[itemType] }

// TypeAt answers the type of the item that has this name, or whose place ends in it, from its letter.
func TypeAt(place string) string {
	for itemType, letter := range letters {
		if strings.HasPrefix(strings.ToUpper(path.Base(place)), letter) {
			return itemType
		}
	}
	return ""
}

func itemName(itemType string, number int) string {
	name := fmt.Sprintf("%s%03d", LetterOf(itemType), number)
	if itemType == spike {
		return name
	}
	return name + ".md"
}

func itemPath(label, itemType string, number int) string {
	place := path.Join(label, folders[itemType], itemName(itemType, number))
	if itemType == spike {
		return path.Join(place, spikeFile)
	}
	return place
}

// A name with more zeros than it needs is not the name of the number, or one number would have two.
func numberIn(name string, pattern *regexp.Regexp, nameOf func(int) string) (int, bool) {
	found := pattern.FindStringSubmatch(name)
	if found == nil {
		return 0, false
	}
	number, err := strconv.Atoi(found[1])
	return number, err == nil && nameOf(number) == name
}

func itemNamed(name string, isFolder bool) (itemType string, number int, isItem bool) {
	itemType, pattern := story, storyName
	switch {
	case isFolder:
		itemType, pattern = spike, spikeName
	case TypeAt(name) == bug:
		itemType, pattern = bug, bugName
	}
	number, isItem = numberIn(name, pattern, func(number int) string { return itemName(itemType, number) })
	return itemType, number, isItem
}

// RecordOf names the record a file belongs to, from its path in the folder that holds the projects, or
// answers nothing. The code beside the README of a spike belongs to the spike. A path that ends in a slash is of a
// folder.
func RecordOf(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) == 2 && parts[1] == projectFile || IterationAt(file) > 0 {
		return file
	}
	if len(parts) < 3 || parts[len(parts)-1] == "" {
		return ""
	}
	if itemType, _, isItem := itemNamed(parts[2], len(parts) > 3); isItem && itemType == TypeIn(file) {
		return parts[2]
	}
	return ""
}

// The file may have a name that is only almost the one of an iteration.
func isIteration(file string) bool {
	parts := strings.Split(file, "/")
	return len(parts) == 3 && parts[1] == iterationsFolder
}

// IterationAt answers the number of the iteration whose file this is, from its path in the folder that holds the
// projects, or 0.
func IterationAt(file string) int {
	if !isIteration(file) {
		return 0
	}
	number, _ := numberIn(path.Base(file), iterationName, iterationFile)
	return number
}

// ItemOf answers the item whose own file this is, from its path in the folder that holds the projects.
func ItemOf(file string) (itemType string, number int, isItem bool) {
	if RecordOf(file) == "" || TypeIn(file) == "" {
		return "", 0, false
	}
	parts := strings.Split(file, "/")
	itemType, number, _ = itemNamed(parts[2], len(parts) > 3)
	return itemType, number, file == itemPath(parts[0], itemType, number)
}

// IsCode answers whether the file is beside the report of a spike, from its path in the folder that holds the projects.
func IsCode(file string) bool {
	_, _, isItem := ItemOf(file)
	return !isItem && RecordOf(file) != "" && strings.Count(file, "/") > 2
}

// IsProjectOfBefore tells, by a path from the root of the repository, the settings of a project of a model before this
// one, which was in the folder of its repository. Now only the code of a spike and the document of a project among the
// records may have a file of that name so deep. The second is never in records that do not say their model, which the
// creation of a project writes.
func IsProjectOfBefore(file string) bool {
	inside, isInside := strings.CutPrefix(file, ProjectsFolder+"/")
	return path.Base(file) == projectFile && strings.Count(file, "/") > 2 && (!isInside || !IsCode(inside))
}

// NameOf answers the name of the item that a file belongs to, such as S012 or K003, or nothing.
func NameOf(file string) string {
	if TypeIn(file) == "" {
		return ""
	}
	return strings.TrimSuffix(strings.Split(file, "/")[2], ".md")
}

// PlaceOf names an iteration or, with 0, the backlog, as a person gives it.
func PlaceOf(iteration int) string {
	if iteration == 0 {
		return Backlog
	}
	return fmt.Sprintf("it%02d", iteration)
}

func numberAlmostIn(name string, pattern *regexp.Regexp) (int, bool) {
	return numberIn(name, pattern, func(int) string { return name })
}

// A folder is almost a record only when it holds the file of one, and a file only when it is
// markdown: pictures and code beside a record may carry its name.
func itemAlmostNamed(tree fs.FS, folder string, entry fs.DirEntry) (string, int) {
	found := almostItem.FindStringSubmatch(entry.Name())
	if found == nil {
		return "", 0
	}
	if entry.IsDir() {
		if _, err := fs.Stat(tree, path.Join(folder, entry.Name(), spikeFile)); err != nil {
			return "", 0
		}
	} else if !strings.EqualFold(path.Ext(entry.Name()), ".md") {
		return "", 0
	}
	number, err := strconv.Atoi(found[2] + found[4])
	if err != nil {
		return "", 0
	}
	itemType := TypeAt(entry.Name())
	return strings.TrimPrefix(itemPath("", itemType, number), folders[itemType]+"/"), number
}

// NumberInName answers the number in the name of a story, a spike or a bug, also when the name is only almost the one
// of a record, or 0.
func NumberInName(name string) int {
	found := almostItem.FindStringSubmatch(name)
	if found == nil {
		return 0
	}
	number, _ := strconv.Atoi(found[2] + found[4])
	return number
}
