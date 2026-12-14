package core

const (
	statusOpen = "open"

	storyPending    = "pending"
	storyInProgress = "in_progress"
	storyDone       = "done"
	storyDiscarded  = "discarded"
)

var storyStatuses = []string{storyPending, storyInProgress, storyDone, storyDiscarded}
