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

func set[T any](t *testing.T, variable *T, value T) {
	usual := *variable
	*variable = value
	t.Cleanup(func() { *variable = usual })
}

// FetchAlways makes every fetch an old one.
func FetchAlways(t *testing.T) { set(t, &recent, 0) }

func NetworkTakesOnly(t *testing.T, limit time.Duration) {
	set(t, &networkLimit, limit)
	set(t, &syncLimit, limit)
	set(t, &slow, limit)
}

var WebAddress = webAddress

func FetchRecently(t *testing.T) { set(t, &recent, time.Minute) }

func HooksTakeOnly(t *testing.T, milliseconds int) {
	set(t, &hooksLimit, time.Duration(milliseconds)*time.Millisecond)
}
