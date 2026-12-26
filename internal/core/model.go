package core

import (
	"errors"
	"sync"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// The release of this xp, which a write that raises the model of the records leaves in its file; a development build has none.
var release string

func SetRelease(given string) { release = given }

// modelWarnings holds what was said of each repository of records, so that a long session says it once.
var modelWarnings sync.Map

// ModelNotices say once that the records are of a model that this xp only reads, or that the file of the model cannot be read.
func (w Workspace) ModelNotices() []string {
	if w.exchanges == nil {
		return nil
	}
	var notices []string
	for _, place := range w.exchanges.places {
		err := w.storeIn(place).LaterModel()
		if err == nil {
			continue
		}
		text := err.Error()
		if later, isLater := errors.AsType[records.Newer](err); isLater {
			text = later.Warning()
		}
		if _, said := modelWarnings.LoadOrStore(place.Folder+"\x00"+text, true); !said {
			notices = append(notices, text)
		}
	}
	return notices
}

// refusedForModel keeps the refusal of a write as the warning, which would say the same again.
func refusedForModel(err error) error {
	if later, isLater := errors.AsType[records.Newer](err); isLater {
		modelWarnings.Store(later.Root+"\x00"+later.Warning(), true)
	}
	return err
}

// modelOf answers the model that the project uses once the change is written.
func modelOf(project records.Project, change gitstore.Change) records.ModelMark {
	var items []records.Item
	version := project.Model()
	hadTheme := map[int]bool{}
	for _, held := range allItems(project) {
		hadTheme[held.Number] = held.Theme != ""
	}
	for _, file := range change.Files {
		if file.Path == project.Path {
			version = max(version, project.SettingsWith(file.Content).Model())
		}
		if itemType, number, isItem := records.ItemOf(file.Path); isItem {
			written := project.ItemWith(records.Item{Path: file.Path, Type: itemType, Number: number}, file.Content)
			items = append(items, written)
			if hadTheme[number] && written.Theme == "" {
				version = max(version, records.ModelWithoutThemes)
			}
		}
	}
	return records.ModelMark{Version: max(version, records.ModelOf(items...)), Release: release}
}
