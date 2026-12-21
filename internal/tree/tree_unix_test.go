//go:build unix

package tree_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
	"github.com/br-arruda/xp-mcp-server/internal/tree"
)

const (
	says    = "says"
	ignores = "ignores"
	asked   = "asked to end"
)

func whenAskedToEnd(does string) {
	switch does {
	case says:
		told := make(chan os.Signal, 1)
		signal.Notify(told, syscall.SIGTERM)
		go func() {
			<-told
			fmt.Println(asked)
			os.Exit(1)
		}()
	case ignores:
		signal.Ignore(syscall.SIGTERM)
	}
}

func cutAtItsLimit(t *testing.T, limit tree.Limit, whenAskedDoes string) *heard {
	t.Helper()
	ctx, reachTheLimit := context.WithCancel(context.Background())
	defer reachTheLimit()
	cmd := chain(ctx, 2)
	cmd.Env = append(cmd.Env, whenAsked+"="+whenAskedDoes)
	said := hear(t, cmd)
	ended := make(chan error, 1)
	go func() { ended <- tree.Run(cmd, limit) }()
	said.waitUp(t, 2)
	reachTheLimit()
	_ = waitFor(t, ended, "the command that was cut")
	return said
}

func TestOnlyATreeThatIsAskedToEndAtItsLimitHasTheTimeToEndByItself(t *testing.T) {
	for name, limit := range map[string]tree.Limit{"Kill": tree.Kill, "AskThenKill": tree.AskThenKill} {
		t.Run(name, func(t *testing.T) {
			said := cutAtItsLimit(t, limit, says)

			_ = said.write.Close()
			wasAsked := false
			for line := range said.lines {
				wasAsked = wasAsked || line == asked
			}
			if want := limit == tree.AskThenKill; wasAsked != want {
				t.Errorf("a process of the tree ended by itself, asked to: %v, want %v", wasAsked, want)
			}
		})
	}
}

// As a connection of ssh may, it does not end when it is asked to.
func TestWhatDoesNotEndWhenItIsAskedToIsKilled(t *testing.T) {
	said := cutAtItsLimit(t, tree.AskThenKill, ignores)

	said.checkNothingIsLeft(t, "the limit")
}

func TestWhatAKilledXPStartedKeepsItsLockForAsLongAsItLives(t *testing.T) {
	said, path := killedXP(t)

	if err := tryLock(t, path); !errors.Is(err, lock.ErrHeld) {
		t.Errorf("Try(Alone) while what a killed xp started lives = %v, want ErrHeld", err)
	}

	for _, pid := range said.pids {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
	}
	said.checkNothingIsLeft(t, "what the killed xp started was killed")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		err := tryLock(t, path)
		if err == nil {
			break
		}
		if !errors.Is(err, lock.ErrHeld) || time.Now().After(deadline) {
			t.Fatalf("Try(Alone) after all that the killed xp started ended = %v, want the lock free", err)
		}
	}
}
