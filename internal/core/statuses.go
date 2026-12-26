package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const (
	storyType     = "story"
	spikeType     = "spike"
	bugType       = "bug"
	iterationType = "iteration"

	statusOpen   = "open"
	statusClosed = "closed"

	statusPending    = "pending"
	statusInProgress = "in_progress"
	statusDone       = "done"
	statusDiscarded  = "discarded"
	statusDeleted    = "deleted"
)

var itemStatuses = []string{statusPending, statusInProgress, statusDone, statusDiscarded}

// listedStatuses also narrow a list to what is blocked, which is no status.
var listedStatuses = append(slices.Clone(itemStatuses), stateBlocked)

func isOfStatus(item records.Item, status string) bool {
	return item.Status == status || status == stateBlocked && item.IsBlocked() ||
		status == statusOpen && item.Status != statusDone && item.Status != statusDiscarded
}

var iterationStatuses = []string{statusOpen, statusClosed}

func unknownStatus(recordType, status string, known []string) error {
	quoted := slices.Clone(known)
	for i, each := range quoted {
		quoted[i] = strconv.Quote(each)
	}
	return fmt.Errorf("unknown %s status %q; use one of %s", recordType, status, strings.Join(quoted, ", "))
}
