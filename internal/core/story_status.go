package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var storyStatuses = []string{"pending", "in_progress", "done", "discarded"}

func checkStatusChange(story Story, to, reason string) error {
	if !slices.Contains(storyStatuses, to) {
		quoted := make([]string, len(storyStatuses))
		for i, status := range storyStatuses {
			quoted[i] = strconv.Quote(status)
		}
		return fmt.Errorf("unknown story status %q; use one of %s", to, strings.Join(quoted, ", "))
	}
	if story.closed() {
		return fmt.Errorf("story %q is %s since %s; a done or discarded story never changes again",
			story.Label, story.Status, story.ClosedAt)
	}
	if story.Status == to {
		return fmt.Errorf("story %q is already %s since %s", story.Label, story.Status, story.since())
	}
	if to == "discarded" && reason == "" {
		return fmt.Errorf("discarding a story needs the argument %q", "reason")
	}
	return nil
}

func (s Story) closed() bool {
	return s.Status == "done" || s.Status == "discarded"
}

func (s Story) since() string {
	if s.Status == "in_progress" {
		return s.StartedAt
	}
	return s.UpdatedAt
}
