package core

const (
	statusOpen   = "open"
	statusClosed = "closed"

	statusPending    = "pending"
	statusInProgress = "in_progress"
	statusDone       = "done"
	statusDiscarded  = "discarded"
	statusDeleted    = "deleted"
)

var itemStatuses = []string{statusPending, statusInProgress, statusDone, statusDiscarded}

var iterationStatuses = []string{statusOpen, statusClosed}
