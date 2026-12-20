package program

import "time"

func StopWatchingSelf() { watched.Store(nil) }

func AskWithin(t interface{ Cleanup(func()) }, limit time.Duration) {
	before := askedTimeout
	askedTimeout = limit
	t.Cleanup(func() { askedTimeout = before })
}

func StopNoticingAlso() { alsoNoticed.Store(nil) }
