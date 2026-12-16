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

	projectFile   = "project.md"
	iterationFile = "iteration.md"
	spikeFile     = "README.md"
)

var (
	iterationName = regexp.MustCompile(`^it(\d{2,9})$`)
	storyName     = regexp.MustCompile(`^S(\d{3,9})\.md$`)
	spikeName     = regexp.MustCompile(`^K(\d{3,9})$`)

	almostIteration = regexp.MustCompile(`^(?i:it|iteration)[-_ ]?(\d{1,9})(?:[-_ ].*)?$`)
	// A short number after a small letter is left out: notes are named s3.md or k8s.md.
	almostItem = regexp.MustCompile(`^([SKsk])[-_ ]?(\d{2,9})(?:\D.*)?$|^([SK])[-_ ]?(\d)(?:[-_ .].*)?$`)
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

func itemPath(folder, itemType string, number int) string {
	if itemType == spike {
		return path.Join(folder, itemName(itemType, number), spikeFile)
	}
	return path.Join(folder, itemName(itemType, number))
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

// IsRecord says whether a path, from the folder that holds the projects, is the one of a record.
func IsRecord(file string) bool {
	parts := strings.Split(file, "/")
	if len(parts) == 2 {
		return parts[1] == projectFile
	}
	if len(parts) < 3 {
		return false
	}
	if _, isIteration := numberIn(parts[1], iterationName, iterationFolder); !isIteration {
		return false
	}
	isSpike := len(parts) == 4 && parts[3] == spikeFile
	_, _, isItem := itemNamed(parts[2], isSpike)
	return isItem && (isSpike || len(parts) == 3) || len(parts) == 3 && parts[2] == iterationFile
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
	if strings.EqualFold(found[1]+found[3], "K") {
		return itemPath("", spike, number), number
	}
	return itemPath("", story, number), number
}
