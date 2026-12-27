package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

func TestEveryWordTheCommandLineDispatchesOnIsALabelNoRecordMayHave(t *testing.T) {
	reserved := core.ReservedLabels()

	for _, word := range slices.Concat(slices.Collect(maps.Keys(subcommands)), slices.Collect(maps.Keys(creations)),
		slices.Collect(maps.Keys(listings)), itemTypeWords, textTypeWords, []string{iterationType, textType, documentType, settingsType, themesType, languageArgument, worktreesArgument, visibilityArgument, citationsArgument, decisionsType}) {
		if !slices.Contains(reserved, word) {
			t.Errorf("the command line dispatches on %q, a word the core does not reserve", word)
		}
	}
}
