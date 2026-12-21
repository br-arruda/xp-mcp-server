package config

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/pelletier/go-toml/v2"
)

// KeepHooks writes in the table of the hooks what the person answered for the repository in the folder, and leaves
// every other byte of the file as it is.
func KeepHooks(home, folder string, accepted bool) error {
	return keep(home, func(before Config, content []byte) (change, bool) {
		want := maps.Clone(before.Hooks)
		want[folder] = accepted
		return change{
			table:   "hooks",
			byHand:  withHook(nil, folder, home, accepted),
			written: withHook(content, folder, home, accepted),
			isDone:  func(after Config) bool { return maps.Equal(after.Hooks, want) },
		}, !maps.Equal(before.Hooks, want)
	})
}

var answerOfHooks = regexp.MustCompile(`(?m)^[ \t]*("(?:[^"\\\n]|\\.)*"|'[^'\n]*')[ \t]*=[ \t]*(true|false)`)

func withHook(content []byte, folder, home string, accepted bool) []byte {
	return inTable(content, "hooks", func(rest []byte) ([]string, []byte) {
		for _, found := range answerOfHooks.FindAllSubmatchIndex(rest, -1) {
			// The person may write it from ~/, and in either kind of string.
			if (givenFolder{keyIn(rest[found[2]:found[3]])}).in(home) == folder {
				return nil, slices.Concat(rest[:found[4]], fmt.Append(nil, accepted), rest[found[5]:])
			}
		}
		return []string{fmt.Sprintf("%s = %t", quoted(folder), accepted)}, rest
	})
}

// keyIn is the text of a key of TOML written in quotes.
func keyIn(quoted []byte) string {
	var key map[string]bool
	if toml.Unmarshal(slices.Concat(quoted, []byte(" = true")), &key) != nil {
		return ""
	}
	for text := range key {
		return text
	}
	return ""
}
