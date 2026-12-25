package gitstore

import (
	"context"
	"time"
)

// allowance is what is left of a limit that counts only the time of what it is for, the remote or the hooks. Nothing
// else that xp does takes it, nor the wait for a lock, however loaded the machine is.
type allowance struct {
	limit, left time.Duration
	// Why it is not to be used at all, or nothing.
	denied error
}

func newAllowance(limit time.Duration) *allowance { return &allowance{limit: limit, left: limit} }

func (a *allowance) spent() time.Duration { return a.limit - a.left }

// spend answers a context that ends with what is left, and is over from the start when nothing is. Stop takes from
// the allowance the time since.
func (a *allowance) spend() (ctx context.Context, stop func()) {
	ctx, cancel := context.WithTimeout(context.Background(), a.left)
	started := time.Now()
	return ctx, func() {
		cancel()
		a.left -= time.Since(started)
	}
}
