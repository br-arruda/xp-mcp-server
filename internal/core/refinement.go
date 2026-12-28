package core

import "strings"

const refineMark = "[Refine]"

// TitleInWords answers the title with the mark of what needs refinement before it, unless a person wrote it there.
func TitleInWords(title string, needsRefinement bool) string {
	if !needsRefinement || hasRefineMark(title) {
		return title
	}
	return refineMark + " " + title
}

func hasRefineMark(title string) bool {
	return len(title) >= len(refineMark) && strings.EqualFold(title[:len(refineMark)], refineMark)
}
