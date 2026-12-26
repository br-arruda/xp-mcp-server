package core

import (
	"bytes"
	"fmt"
	"io/fs"
	"slices"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// Themes is what the items of a project have in the field that a tag took the place of.
type Themes struct {
	Project string
	Themes  []Theme
	// What to correct by hand first: the items there keep their themes.
	Problems []string
}

// Theme is one theme, the tag that it becomes and the items that have it.
type Theme struct {
	Name, Tag string
	Items     []int
}

// ReadThemes answers those of every project of the repository, or of the one given.
func (w Workspace) ReadThemes(label string) ([]Themes, error) {
	labels, err := w.labelsOrAll(label)
	if err != nil {
		return nil, err
	}
	var all []Themes
	for _, each := range labels {
		if err := w.read(each, func(project records.Project, _ fs.FS) error {
			found, _ := w.themesOf(project)
			all = append(all, found)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// ConvertThemes makes a tag of each theme of the project, in one commit. A closed item changes too, since the tag says
// what the theme did.
func (w Workspace) ConvertThemes(label string) (converted Themes, err error) {
	err = w.write(label, named{}, func(d *draft) error {
		found, items := w.themesOf(d.project)
		converted = found
		for _, item := range items {
			content, err := fs.ReadFile(d.tree, item.Path)
			if err != nil {
				return err
			}
			if content, err = d.project.ThemeAsTag(item.Path, content); err != nil {
				return err
			}
			d.change.Files = append(d.change.Files, records.File{Path: item.Path, Content: content})
		}
		d.change.Message = fmt.Sprintf("%s: the themes of %d items became tags", d.project.Label, len(items))
		return nil
	}, func(records.Project, newNumbers) error { return nil })
	return converted, err
}

func (w Workspace) themesOf(project records.Project) (found Themes, items []records.Item) {
	found.Project = project.Label
	toCorrect := slices.Clone(project.Problems)
	for _, item := range allItems(project) {
		if item.Theme == "" || broken(project, func(path string) bool { return inFolder(path)(item.Path) }) != nil {
			continue
		}
		tag := records.TagOfTheme(item.Theme)
		if tag == "" {
			toCorrect = append(toCorrect, records.Problem{Path: item.Path,
				Text: fmt.Sprintf("the theme %q has no letter and no digit, so it cannot be a tag; write a tag in its place", item.Theme)})
			continue
		}
		items = append(items, item)
		n := slices.IndexFunc(found.Themes, func(theme Theme) bool { return theme.Name == item.Theme })
		if n < 0 {
			n = len(found.Themes)
			found.Themes = append(found.Themes, Theme{Name: item.Theme, Tag: tag})
		}
		found.Themes[n].Items = append(found.Themes[n].Items, item.Number)
	}
	found.Problems = w.problems(toCorrect)
	return found, items
}

func (w Workspace) labelsOrAll(label string) ([]string, error) {
	if label != "" {
		return []string{label}, nil
	}
	if w.repository == (Repository{}) {
		return nil, errNotOpened
	}
	w.refresh(w.placesOf(""))
	projects, err := w.projectsIn(w.placesOf(""))
	if err != nil {
		return nil, err
	}
	var labels []string
	for _, project := range projects {
		if w.checkBelongs(project) == nil {
			labels = append(labels, project.Label)
		}
	}
	if len(labels) == 0 {
		// It says why there is none, and what to do.
		_, err = w.chooseRefreshed("")
	}
	return labels, err
}

// themesToTags leaves with its theme an item that is written as it was, for nothing of it changes.
func (d *draft) themesToTags() error {
	items := allItems(d.project)
	for n, file := range d.change.Files {
		if _, _, isItem := records.ItemOf(file.Path); !isItem {
			continue
		}
		// A file that the plan did not read is not read here, or one that a person put there meanwhile would be written over.
		if slices.ContainsFunc(items, func(item records.Item) bool { return item.Path == file.Path }) {
			was, err := fs.ReadFile(d.tree, file.Path)
			if err != nil {
				return err
			}
			if bytes.Equal(was, file.Content) {
				continue
			}
		}
		content, err := d.project.ThemeAsTag(file.Path, file.Content)
		if err != nil {
			return err
		}
		d.change.Files[n].Content = content
	}
	return nil
}
