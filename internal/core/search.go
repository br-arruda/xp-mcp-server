package core

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/br-arruda/xp-mcp-server/internal/records"
	"golang.org/x/text/unicode/norm"
)

// searchedStatuses are the ones of a list and two that are no status either: what is not known to be closed, and all.
var searchedStatuses = append([]string{statusOpen, "all"}, listedStatuses...)

// SearchItems answers the items that have every one of the words, each with the line where one of them was found, of
// those that are open unless the filter says another status.
func (w Workspace) SearchItems(words string, filter ItemFilter) (Items, error) {
	filter.Status = cmp.Or(filter.Status, statusOpen)
	if !slices.Contains(searchedStatuses, filter.Status) {
		return Items{}, unknownStatus("item", filter.Status, searchedStatuses)
	}
	// Who looks in what is closed looks more often for something recent, and the server answers only the first ones.
	mayBeClosed := slices.Contains([]string{"all", statusDone, statusDiscarded}, filter.Status)
	if filter.Status == "all" {
		filter.Status = ""
	}
	if types := []string{"", storyType, spikeType, bugType}; !slices.Contains(types, filter.Type) {
		return Items{}, fmt.Errorf("unknown type %q; use story, spike or bug", filter.Type)
	}
	folded := strings.Fields(fold(words))
	if len(folded) == 0 {
		return Items{}, errors.New("give at least one word to search for")
	}
	items, err := w.readItems(filter, folded)
	if mayBeClosed {
		slices.SortStableFunc(items.Items, func(a, b ListedItem) int { return cmp.Compare(b.Iteration, a.Iteration) })
	}
	return items, err
}

// lineWith answers the first line of the item that has one of the words, or nothing when a word is nowhere in it.
func lineWith(words []string, project records.Project, item records.Item) string {
	content, _ := project.Content(item.Path)
	text, err := project.Body(item.Path, content)
	if err != nil {
		text = string(content)
	}
	fields := []string{TitleInWords(item.Title, item.IsToRefine()), strings.Join(item.Tags, " "), item.Origin, item.Code, item.Blocked, item.DiscardReason, text}
	var first string
	missing := slices.Clone(words)
	for line := range strings.Lines(strings.Join(fields, "\n")) {
		folded := fold(line)
		missing = slices.DeleteFunc(missing, func(word string) bool {
			at := strings.Index(folded, word)
			if at >= 0 && first == "" {
				first = cutAround(line, at)
			}
			return at >= 0
		})
	}
	if len(missing) > 0 {
		return ""
	}
	return first
}

// fold answers a text as a search compares it. It takes each character apart, so that a place in what it answers can be
// found in the text.
func fold(text string) string {
	var folded strings.Builder
	for _, given := range text {
		if given <= unicode.MaxASCII {
			folded.WriteRune(unicode.ToLower(given))
			continue
		}
		for _, part := range norm.NFD.String(string(given)) {
			if !unicode.Is(unicode.Mn, part) {
				folded.WriteRune(unicode.ToLower(unicode.ToUpper(part)))
			}
		}
	}
	return folded.String()
}

// cutAround keeps in sight what is at a place of the folded line, for a paragraph is one line and may be long.
func cutAround(line string, at int) string {
	const longest, before = 80, 30
	characters := []rune(strings.TrimSpace(line))
	if len(characters) <= longest {
		return string(characters)
	}
	at -= len(line) - len(strings.TrimLeftFunc(line, unicode.IsSpace))
	place := 0
	for ; place < len(characters); place++ {
		if at -= len(fold(string(characters[place]))); at < 0 {
			break
		}
	}
	start := min(max(0, place-before), len(characters)-longest)
	cut := strings.TrimSpace(string(characters[start : start+longest]))
	if start > 0 {
		cut = "…" + cut
	}
	if start+longest < len(characters) {
		cut += "…"
	}
	return cut
}
