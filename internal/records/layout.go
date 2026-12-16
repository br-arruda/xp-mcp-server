package records

import (
	"fmt"
	"regexp"
	"strconv"
)

const (
	story = "story"
	spike = "spike"

	projectFile   = "project.md"
	iterationFile = "iteration.md"
	spikeFile     = "README.md"
)

var (
	iterationName = regexp.MustCompile(`^it(\d{2,9})$`)
	storyName     = regexp.MustCompile(`^S(\d{3,9})\.md$`)
	spikeName     = regexp.MustCompile(`^K(\d{3,9})$`)
)

func iterationFolder(number int) string {
	return fmt.Sprintf("it%02d", number)
}

func itemName(itemType string, number int) string {
	if itemType == spike {
		return fmt.Sprintf("K%03d", number)
	}
	return fmt.Sprintf("S%03d.md", number)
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
	if isFolder {
		itemType, pattern = spike, spikeName
	}
	number, isItem = numberIn(name, pattern, func(number int) string { return itemName(itemType, number) })
	return itemType, number, isItem
}
