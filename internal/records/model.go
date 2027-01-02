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

// LastModel is the version of the model of the records that this xp writes, and the only one that it changes. Records
// that have no ModelFile yet take it with their first write.
const LastModel = 6

// FirstModel is of the records of before that have no ModelFile, written by the versions of xp that knew none.
var FirstModel = ModelMark{Version: 1}

// UpToModel says to the person and to an assistant what this xp writes.
func UpToModel() string { return fmt.Sprintf("which writes the records up to model %d", LastModel) }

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

// IsBefore tells that the records have to pass to the last model before they are read.
func (m ModelMark) IsBefore(last int) bool { return 0 < m.Version && m.Version < last }

// WhatPasses names the release that has what takes the records of before to model 6, and the page that says how.
const WhatPasses = "the scripts of the release v0.27.0 of xp, in https://github.com/br-arruda/xp-mcp-server/tree/v0.27.0/scripts, " +
	"as https://github.com/br-arruda/xp-mcp-server/blob/v0.27.0/README.md#records-of-before says"

// OtherModel says that the records are of a model that this xp does not write.
type OtherModel struct {
	Records ModelMark
	// Where the records are, as the person finds them.
	Root string
	// The last model that this xp writes.
	Known int
}

func (n OtherModel) Error() string {
	if n.Records.IsBefore(n.Known) {
		return n.passage()
	}
	return fmt.Sprintf("the records in %s are of model %d, and this xp writes only up to model %d, so it reads them and changes nothing; "+
		"to change them, %s", n.Root, n.Records.Version, n.Known, n.install())
}

// Warning is what a reading says once.
func (n OtherModel) Warning() string {
	if n.Records.IsBefore(n.Known) {
		return n.passage()
	}
	return fmt.Sprintf("the records in %s are of model %d, and this xp writes only up to model %d, so it only reads them; to change them, %s",
		n.Root, n.Records.Version, n.Known, n.install())
}

func (n OtherModel) passage() string {
	return fmt.Sprintf("the records in %s are of model %d, which this xp does not read, so it changes nothing; before this version is used, "+
		"they pass to model %d by %s", n.Root, n.Records.Version, n.Known, WhatPasses)
}

func (n OtherModel) install() string {
	if n.Records.Release == "" {
		return fmt.Sprintf("install a later release of xp, which writes model %d", n.Records.Version)
	}
	return fmt.Sprintf("install xp %s or a later release", n.Records.Release)
}
