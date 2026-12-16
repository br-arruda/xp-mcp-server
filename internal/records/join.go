package records

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// Numbered answers, by its number, the folder of each iteration and the place of each item that the
// paths of the files of one project name.
func Numbered(files []string) (iterations, items map[int]string) {
	iterations, items = map[int]string{}, map[int]string{}
	for _, file := range files {
		parts := strings.Split(file, "/")
		if len(parts) < 3 {
			continue
		}
		iteration, isIteration := numberIn(parts[1], iterationName, iterationFolder)
		if !isIteration {
			continue
		}
		iterations[iteration] = path.Join(parts[:2]...)
		if _, item, isItem := itemNamed(parts[2], len(parts) > 3); isItem {
			items[item] = path.Join(parts[:3]...)
		}
	}
	return iterations, items
}

// LastNumbers answers the greatest number of an iteration and of an item, almost right names included.
func (p Project) LastNumbers() (iteration, item int) {
	for _, held := range p.Iterations {
		iteration = max(iteration, held.Number)
	}
	return iteration, p.lastItem
}

// IterationPlace and ItemPlace answer where a record goes with another number; the one of an item is
// beside where it is.
func IterationPlace(place string, number int) string {
	return path.Join(path.Dir(place), iterationFolder(number))
}

func ItemPlace(place string, number int) string {
	return path.Join(path.Dir(place), itemName(typeAt(place), number))
}

func typeAt(place string) string {
	if strings.HasPrefix(path.Base(place), "K") {
		return spike
	}
	return story
}

// Describe names the record a file belongs to as a person does, or answers the path.
func Describe(file string) string {
	parts := strings.Split(file, "/")
	if len(parts) == 2 && parts[1] == projectFile {
		return "the settings of " + parts[0]
	}
	if RecordOf(file) == "" {
		return file
	}
	if len(parts) == 3 && parts[2] == iterationFile {
		number, _ := numberIn(parts[1], iterationName, iterationFolder)
		return fmt.Sprintf("iteration %d of %s", number, parts[0])
	}
	itemType, number, _ := itemNamed(parts[2], len(parts) > 3)
	return fmt.Sprintf("%s %d of %s", itemType, number, parts[0])
}

const updatedAt = "updated_at:"

// WithTheLastUpdate gives to the three versions of a record the same updated_at, the later of the two
// that were changed, so that the date of a change is no conflict. Where it cannot be told, they stay.
func WithTheLastUpdate(base, ours, theirs []byte) (newBase, newOurs, newTheirs []byte) {
	our, ourLine := updateIn(ours)
	their, theirLine := updateIn(theirs)
	if ourLine == "" || theirLine == "" {
		return base, ours, theirs
	}
	last := ourLine
	if their.After(our) {
		last = theirLine
	}
	_, baseLine := updateIn(base)
	return replaceLine(base, baseLine, last), replaceLine(ours, ourLine, last), replaceLine(theirs, theirLine, last)
}

func replaceLine(content []byte, line, by string) []byte {
	if line == "" {
		return content
	}
	return []byte(strings.Replace(string(content), "\n"+line, "\n"+by, 1))
}

func updateIn(content []byte) (at time.Time, line string) {
	lines := splitLines(string(content))
	for n, line := range lines {
		if n > 0 && isMark(line) {
			break
		}
		value, isIt := strings.CutPrefix(line, updatedAt)
		if n == 0 || !isIt {
			continue
		}
		for _, layout := range []string{time.DateOnly, time.RFC3339} {
			if at, err := time.Parse(layout, strings.Trim(value, yamlSpaces+`"'`)); err == nil {
				return at, line
			}
		}
	}
	return time.Time{}, ""
}
