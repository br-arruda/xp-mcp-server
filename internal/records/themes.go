package records

import (
	"regexp"
	"slices"
	"strings"
)

// themeField had one value for each item, until model 3 made of it one more of the tags. It is still read, because an
// earlier xp may have written it.
const themeField = "theme"

// ModelWithoutThemes is the model of the records once a theme became a tag: an earlier xp would not know that it is there.
const ModelWithoutThemes = 3

var betweenWords = regexp.MustCompile(`[^\p{L}\p{Nd}]+`)

// TagOfTheme answers the tag that a theme becomes, or nothing for one with no letter and no digit.
func TagOfTheme(theme string) string {
	tag := Tag(theme)
	if isTag(tag) {
		return tag
	}
	tag = betweenWords.ReplaceAllStringFunc(tag, func(between string) string {
		if isTag("a" + between) {
			return between
		}
		return "-"
	})
	return strings.Trim(tag, "-_./")
}

// ThemeAsTag answers the file of an item with its theme among its tags, and as it is with a theme that is no tag, or with
// one of the two fields to correct.
func (p Project) ThemeAsTag(file string, content []byte) ([]byte, error) {
	held, _ := inspect(file, content, p.Settings.Sections)
	tag := TagOfTheme(held.fields[themeField])
	if tag == "" || held.wrong[tagsField] {
		return content, nil
	}
	return p.Change(file, content, RemoveField(themeField), SetField(tagsField, withTag(held.tags, tag)))
}

func (held contents) tagsWithTheme() []string {
	tag := TagOfTheme(held.fields[themeField])
	if tag == "" {
		return held.tags
	}
	return withTag(slices.Clone(held.tags), tag)
}

// A theme that was not converted is no news of any model.
func (i Item) hasTagsOfItsOwn() bool {
	return len(i.Tags) > 0 && !slices.Equal(i.Tags, []string{TagOfTheme(i.Theme)})
}
