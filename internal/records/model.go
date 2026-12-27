package records

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ModelFile is at the root of the repository of the records, apart from every project, because a host that writes one of
// them reads all the others and sends them along.
const ModelFile = "xp-model"

// LastModel is the version of the model of the records that this xp writes; it only reads records of a later one.
const LastModel = 4

// UpToModel says to the person and to an assistant what this xp writes.
func UpToModel() string { return fmt.Sprintf("which writes the records up to model %d", LastModel) }

// FirstModel is of the records that have no ModelFile: those of the versions of xp that wrote none, and those that use
// nothing that came after them.
var FirstModel = ModelMark{Version: 1}

// ModelMark is what ModelFile says: the version of the model and the release of xp that raised the records to it, so that
// an older xp can name the one to install. A development build has no release.
type ModelMark struct {
	Version int
	Release string
}

const releasePrefix = "xp "

// A release is named as a version, and nothing else: the file comes from other hosts, and a hook may read it.
var release = regexp.MustCompile(`^v?\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

func (m ModelMark) Content() []byte {
	text := strconv.Itoa(m.Version) + "\n"
	if release.MatchString(m.Release) {
		text += releasePrefix + m.Release + "\n"
	}
	return []byte(text)
}

var errNoModel = errors.New("it has to have a number, the version of the model of the records, such as 2, in its first line, and " +
	"in the second, when there is one, xp and the release that raised them to it, such as xp 0.9.0")

func ReadModel(content []byte) (ModelMark, error) {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n"), "\n")
	version, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || version < 1 || len(lines) > 2 {
		return ModelMark{}, errNoModel
	}
	mark := ModelMark{Version: version}
	if len(lines) == 2 {
		given, isRelease := strings.CutPrefix(strings.TrimSpace(lines[1]), releasePrefix)
		if !isRelease || !release.MatchString(given) {
			return ModelMark{}, errNoModel
		}
		mark.Release = given
	}
	return mark, nil
}

// modelChange is a version of the model, with what a record that uses what came with it has. A change of the model
// that comes next is one more of them.
type modelChange struct {
	version  int
	isUsedBy func(Item) bool
}

var modelChanges = []modelChange{
	{version: 2, isUsedBy: func(item Item) bool {
		return item.Type == bug || item.Blocked != "" || item.hasTagsOfItsOwn()
	}},
	{version: 3, isUsedBy: func(item Item) bool {
		return item.Priority == insane || item.Priority == lowest || item.Holder != Holder{}
	}},
}

// ModelOf answers the last version of the model whose news one of the items uses.
func ModelOf(items ...Item) int {
	version := FirstModel.Version
	for _, change := range modelChanges {
		for _, item := range items {
			if change.isUsedBy(item) {
				version = max(version, change.version)
				break
			}
		}
	}
	return version
}

// Model answers the last version of the model whose news the project uses.
func (p Project) Model() int {
	var items []Item
	for _, iteration := range p.Iterations {
		items = append(items, iteration.Items...)
	}
	return max(p.Settings.Model(), ModelOf(items...))
}

const (
	modelWithWorktrees  = 3
	modelWithVisibility = 4
)

// Model answers the version of the model that brought what the settings say.
func (s Settings) Model() int {
	switch {
	case s.Visibility != "" || s.Citations != "":
		return modelWithVisibility
	case s.Worktrees != "":
		return modelWithWorktrees
	default:
		return FirstModel.Version
	}
}

// Newer says that the records are of a model that this xp only reads.
type Newer struct {
	Records ModelMark
	// Where the records are, as the person finds them.
	Root string
	// The last model that this xp writes.
	Known int
}

func (n Newer) Error() string {
	return fmt.Sprintf("the records in %s are of model %d, and this xp writes only up to model %d, so it reads them and changes nothing; "+
		"to change them, %s", n.Root, n.Records.Version, n.Known, n.install())
}

// Warning is what a reading says once.
func (n Newer) Warning() string {
	return fmt.Sprintf("the records in %s are of model %d, and this xp writes only up to model %d, so it only reads them; to change them, %s",
		n.Root, n.Records.Version, n.Known, n.install())
}

func (n Newer) install() string {
	if n.Records.Release == "" {
		return fmt.Sprintf("install a later release of xp, which writes model %d", n.Records.Version)
	}
	return fmt.Sprintf("install xp %s or a later release", n.Records.Release)
}
