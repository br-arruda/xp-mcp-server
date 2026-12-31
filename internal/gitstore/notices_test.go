package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func untold(t *testing.T, h host) gitstore.Notices {
	t.Helper()
	notices, err := h.Untold()
	if err != nil {
		t.Fatal(err)
	}
	return notices
}

// Both hosts started story 1 and created a story 3, and what is there is on the remote.
func withSomethingToTell(t *testing.T) (here host, remote string) {
	t.Helper()
	here, there, remote := twoHosts(t)
	for name, h := range map[string]host{"desk": there, "laptop": here} {
		mustWrite(t, h.Store, "start", story, started(before, name))
		mustWrite(t, h.Store, "create", "sample/stories/S003.md", titled("from "+name))
	}
	there.mustExchange(t)
	return here, remote
}

func checkUntold(t *testing.T, h host) {
	t.Helper()
	notices := untold(t, h)
	if want := []gitstore.AlreadyStarted{onDesk("story", 1)}; !reflect.DeepEqual(notices.Started, want) {
		t.Errorf("Untold() = %+v, want the start that was lost, %+v", notices, want)
	}
	if len(notices.Renumbered) != 1 || notices.Renumbered[0].From != 3 || notices.Renumbered[0].To != 4 || notices.Renumbered[0].Changed.SHA == "" {
		t.Errorf("Untold() = %+v, want story 3 as 4", notices)
	}
}

func TestWhatAJoinDidIsKeptUntilItIsTold(t *testing.T) {
	here, _ := withSomethingToTell(t)
	here.mustExchange(t)
	checkUntold(t, here)
	told := untold(t, here)
	here.mustExchange(t)
	checkUntold(t, here)

	first := gitstore.Notices{Started: told.Started}
	if err := here.Told(first); err != nil {
		t.Fatal(err)
	}
	if left := untold(t, here); len(left.Started) != 0 || len(left.Renumbered) != 1 {
		t.Errorf("Untold() = %+v, want only what was not told", left)
	}
	if err := here.Told(told); err != nil {
		t.Fatal(err)
	}
	if left := untold(t, here); len(left.Started)+len(left.Renumbered) != 0 {
		t.Errorf("Untold() = %+v, want nothing", left)
	}
	if _, err := os.Stat(filepath.Join(here.root, ".git/xp-notices")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file of the notices is still there: %v", err)
	}
}

func TestWhatAKilledCommandJoinedIsStillTold(t *testing.T) {
	for name, at := range map[string]string{
		"before git knows of the join": "read-tree -i -m",
		"before the branch moves":      "update-ref -m xp: join HEAD",
		"while it sends":               "push",
	} {
		t.Run(name, func(t *testing.T) {
			here, remote := withSomethingToTell(t)
			t.Run("killed", func(t *testing.T) {
				gittest.BeforeGit(t, at, standin.KillTheCaller)
				if err := syncProcess(here, remote).Run(); err == nil {
					t.Fatal("the command was not killed")
				}
			})

			if err := here.Read(func(fs.FS) error { return nil }); err != nil {
				t.Fatal(err)
			}

			checkUntold(t, here)
		})
	}
}

// What was killed had moved the branch, and a person committed over it.
func TestAJoinThatAPersonWentOnFromIsStillTold(t *testing.T) {
	here, remote := withSomethingToTell(t)
	t.Run("killed", func(t *testing.T) {
		joining, before := filepath.Join(here.root, ".git/xp-joining"), filepath.Join(here.root, ".git/xp-joining-before")
		gittest.BeforeGit(t, "push", func(call *standin.Call) standin.Then {
			copyFile(t, before, joining)
			return standin.KillTheCaller(call)
		})
		gittest.BeforeGit(t, "update-ref -m xp: join HEAD", func(*standin.Call) standin.Then {
			copyFile(t, joining, before)
			return standin.GoOn
		})
		if err := syncProcess(here, remote).Run(); err == nil {
			t.Fatal("the command was not killed")
		}
	})
	if err := os.Remove(filepath.Join(here.root, ".git/xp-notices")); err != nil {
		t.Fatal(err)
	}
	here.git(t, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--allow-empty", "--message", "by hand")

	if err := here.Read(func(fs.FS) error { return nil }); err != nil {
		t.Fatal(err)
	}

	checkUntold(t, here)
}

func TestAnUndoneJoinLeavesNothingToTell(t *testing.T) {
	here, _ := withSomethingToTell(t)
	t.Run("refused", func(t *testing.T) {
		gittest.BeforeGit(t, "update-ref -m xp: join HEAD", standin.Fail("refused\n", 1))
		if out := here.Exchange(); out.Reason == "" {
			t.Fatal("the join was not refused")
		}
	})

	if left := untold(t, here); len(left.Started)+len(left.Renumbered) != 0 {
		t.Errorf("Untold() = %+v, want nothing of a join that was undone", left)
	}
	here.mustExchange(t)
	checkUntold(t, here)
}

func TestAFileOfNoticesThatCannotBeReadStopsNoJoinAndIsWrittenAgain(t *testing.T) {
	here, _ := withSomethingToTell(t)
	if err := os.WriteFile(filepath.Join(here.root, ".git/xp-notices"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	here.mustExchange(t)

	checkUntold(t, here)
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	content, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(to, content, 0o600)
	}
	if err != nil {
		t.Error(err)
	}
}

func TestAProjectThatMayBeASecondBacklogIsKeptWhileTheOtherNoticesAreToldAndForgotten(t *testing.T) {
	here, _ := withSomethingToTell(t)
	const project = "acme/repo/feature-b"
	for _, isNew := range []bool{true, false} {
		if kept, err := here.KeepMayBeSecond(project); err != nil || kept != isNew {
			t.Fatalf("KeepMayBeSecond() = %v, %v, want %v", kept, err, isNew)
		}
	}
	here.mustExchange(t)
	checkUntold(t, here)
	others := untold(t, here)
	others.MayBeSecond = nil

	if err := here.Told(others); err != nil {
		t.Fatal(err)
	}

	if left := untold(t, here); !reflect.DeepEqual(left.MayBeSecond, []string{project}) || len(left.Started)+len(left.Renumbered) != 0 {
		t.Errorf("Untold() = %+v, want only the project", left)
	}
	if err := here.Told(gitstore.Notices{MayBeSecond: []string{project}}); err != nil {
		t.Fatal(err)
	}
	if left := untold(t, here); len(left.MayBeSecond) != 0 {
		t.Errorf("Untold() = %+v, want nothing", left)
	}
}
