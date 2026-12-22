package tree

import "testing"

// BetweenStartAndJob has the test stand where a program was started and is in no job yet.
func BetweenStartAndJob(t *testing.T, stand func()) {
	usual := beforeTheJob
	beforeTheJob = stand
	t.Cleanup(func() { beforeTheJob = usual })
}
