package gitstore

import (
	"testing"
	"time"
)

func WaitForGitOnly(t *testing.T, limit time.Duration) {
	usual := gitLimit
	gitLimit = limit
	t.Cleanup(func() { gitLimit = usual })
}
