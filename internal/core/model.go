package core

import (
	"errors"
	"sync"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// The release of this xp, which a write that raises the model of the records leaves in its file; a development build has none.
var release string

func SetRelease(given string) { release = given }

// modelWarnings holds what was said of each repository of records, so that a long session says it once.
var modelWarnings sync.Map

// ModelNotices say once that the records are of a model that this xp does not write, or that the file of the model cannot be read.
func (w Workspace) ModelNotices() []string {
	if w.exchanges == nil {
		return nil
	}
	var notices []string
	for _, place := range w.exchanges.places {
		err := w.storeIn(place).OtherModel()
		if err == nil {
			continue
		}
		text := err.Error()
		if other, isOther := errors.AsType[records.OtherModel](err); isOther {
			text = other.Warning()
		}
		if _, said := modelWarnings.LoadOrStore(place.Folder+"\x00"+text, true); !said {
			notices = append(notices, text)
		}
	}
	return notices
}

// refusedForModel keeps the refusal of a write as the warning, which would say the same again.
func refusedForModel(err error) error {
	if other, isOther := errors.AsType[records.OtherModel](err); isOther {
		modelWarnings.Store(other.Root+"\x00"+other.Warning(), true)
	}
	return err
}
