package program

import (
	"context"
	"os/exec"
	"time"
)

func StopWatchingSelf() { watched.Store(nil) }

func AskWithin(t interface{ Cleanup(func()) }, limit time.Duration) {
	before := askedTimeout
	askedTimeout = limit
	t.Cleanup(func() { askedTimeout = before })
}

func StopNoticingAlso() { alsoNoticed.Store(nil) }

func AskedForItsVersion(ctx context.Context, path string) *exec.Cmd {
	return askedForItsVersion(ctx, path)
}
