package core

const (
	statusOpen   = "open"
	statusClosed = "closed"

	statusPending    = "pending"
	statusInProgress = "in_progress"
	statusDone       = "done"
	statusDiscarded  = "discarded"
)

var itemStatuses = []string{statusPending, statusInProgress, statusDone, statusDiscarded}
