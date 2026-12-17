package core

import (
	"errors"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// refusedByHooks answers what the hooks found in what was given to a write, when they told each place.
func refusedByHooks(err error) (found []gitstore.Found, isWhole bool) {
	refused, isRefused := errors.AsType[gitstore.Refused](err)
	return refused.Found, isRefused && !refused.ByHand && refused.Others == ""
}

// inGiven answers the problem with its line in what was given, which is the end of the file: xp writes the fields, which
// are above.
func inGiven(found gitstore.Found, given string) records.Problem {
	line := 0
	if found.Line > 0 {
		line = max(0, found.Line-found.Lines+gitstore.LinesOf(given))
	}
	return records.Problem{Line: line, Text: found.Text}
}

// OfText makes of a refusal of the hooks what the person can correct in the one text that they gave.
func OfText(err error, given string) error {
	found, isWhole := refusedByHooks(err)
	if !isWhole {
		return err
	}
	var refused NotAccepted
	for _, one := range found {
		refused = append(refused, inGiven(one, given))
	}
	return refused
}

// ofFolder does the same for many files. A new item is known by the place that xp gave it.
func ofFolder(err error, folder Folder, saved map[string]File, created map[string]string) error {
	found, isWhole := refusedByHooks(err)
	if !isWhole {
		return err
	}
	refused := NotAcceptedIn{}
	for _, one := range found {
		file := one.Path
		for place, from := range created {
			if inFolder(place)(one.Path) {
				file = from + strings.TrimPrefix(one.Path, place)
			}
		}
		file = folder.short(file)
		refused[file] = append(refused[file], inGiven(one, saved[file].Text))
	}
	return refused
}
