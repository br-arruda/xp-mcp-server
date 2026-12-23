package tree

import "testing"

// BetweenStartAndJob has the test stand where a program was started and is not yet in the job of its command.
func BetweenStartAndJob(t *testing.T, stand func()) {
	usual := beforeTheJob
	beforeTheJob = stand
	t.Cleanup(func() { beforeTheJob = usual })
}
