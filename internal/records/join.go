package records

import (
	"fmt"
	"path"
	"slices"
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
		if !isIteration && parts[1] != Backlog {
			continue
		}
		if isIteration {
			iterations[iteration] = path.Join(parts[:2]...)
		}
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
	return iteration, p.lastItem()
}

// IsTaken answers whether a file has the number of an item, or almost has it, wherever it is in the project.
func (p Project) IsTaken(number int) bool { return slices.Contains(p.taken, number) }

func (p Project) lastItem() int { return slices.Max(append([]int{0}, p.taken...)) }

// IterationPlace and ItemPlace answer where a record goes with another number; the one of an item is
// beside where it is.
func IterationPlace(place string, number int) string {
	return path.Join(path.Dir(place), iterationFolder(number))
}

func ItemPlace(place string, number int) string {
	return path.Join(path.Dir(place), itemName(TypeAt(place), number))
}

// FileAt answers the file of the item that is at a place.
func FileAt(place string) string {
	if TypeAt(place) == spike {
		return path.Join(place, spikeFile)
	}
	return place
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

const (
	updatedAt = "updated_at:"
	blockedAt = "blocked_at:"
)

// withTheLastUpdate gives to the base and to the two sides the same updated_at, the later of those that
// the sides have, so that the date of a change is no conflict. Where it cannot be told, they stay.
func withTheLastUpdate(texts [3]string) [3]string {
	our, ourLine := updateIn(texts[1])
	their, theirLine := updateIn(texts[2])
	if ourLine == "" || theirLine == "" {
		return texts
	}
	last := ourLine
	if their.After(our) {
		last = theirLine
	}
	for n := range texts {
		if _, line := updateIn(texts[n]); line != "" {
			texts[n] = strings.Replace(texts[n], "\n"+line, "\n"+last, 1)
		}
	}
	return texts
}

// withTheFirstBlock lets the date of a block, which xp writes, make no conflict and not be lost: of two given apart the
// earliest stays, and where one side took the block away the date goes with the new reason of the other.
func withTheFirstBlock(texts [3]string) [3]string {
	_, was := dateIn(texts[0], blockedAt)
	our, ourLine := dateIn(texts[1], blockedAt)
	their, theirLine := dateIn(texts[2], blockedAt)
	switch {
	case ourLine != "" && theirLine != "" && ourLine != was && theirLine != was:
		if their.Before(our) {
			texts[1] = strings.Replace(texts[1], "\n"+ourLine, "\n"+theirLine, 1)
		} else {
			texts[2] = strings.Replace(texts[2], "\n"+theirLine, "\n"+ourLine, 1)
		}
	case was != "" && (ourLine == "") != (theirLine == ""):
		kept := texts[1]
		if ourLine == "" {
			kept = texts[2]
		}
		if lineOf(kept, blocked+":") != lineOf(texts[0], blocked+":") {
			texts[0] = strings.Replace(texts[0], "\n"+was, "\n", 1)
		}
	}
	return texts
}

// anyItem stands for the path of the item, which a join does not know: the two fields are the same in every item.
const anyItem = "project/it01/S001.md"

// withTheThemesAsTags reads the three versions as if each theme were already a tag, where a side has the theme no more.
// Joined each field apart, a theme that became a tag here and the tag that repeats it taken out there would leave neither.
func withTheThemesAsTags(texts [3]string) [3]string {
	hasTheme := func(text string) bool { return lineOf(text, themeField+":") != "" }
	if !hasTheme(texts[0]) || texts[1] == "" || texts[2] == "" || hasTheme(texts[1]) && hasTheme(texts[2]) {
		return texts
	}
	read := texts
	for n, text := range texts {
		content, err := Project{}.ThemeAsTag(anyItem, []byte(text))
		if err != nil || hasTheme(string(content)) {
			return texts
		}
		read[n] = string(content)
	}
	return read
}

func updateIn(content string) (at time.Time, line string) { return dateIn(content, updatedAt) }

func dateIn(content, name string) (at time.Time, line string) {
	line = lineOf(content, name)
	value := strings.Trim(strings.TrimPrefix(line, name), yamlSpaces+`"'`)
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if at, err := time.Parse(layout, value); err == nil {
			return at, line
		}
	}
	return time.Time{}, ""
}

// lineOf answers the first line of a field, or nothing.
func lineOf(content, name string) string {
	for n, line := range splitLines(content) {
		if n > 0 && isMark(line) {
			break
		}
		if n > 0 && strings.HasPrefix(line, name) {
			return line
		}
	}
	return ""
}
