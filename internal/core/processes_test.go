package core_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	processRole    = "XP_TEST_ROLE"
	processStart   = "XP_TEST_START_AT"
	processVersion = "XP_TEST_VERSION"
)

// Each answers what a process wrote, or the error of what was refused to it.
var roles = map[string]func(core.Workspace, string) error{
	"create project": func(w core.Workspace, _ string) error {
		return errorOf(w.CreateProject(core.NewProject{Label: "sample"}))
	},
	"create stories": func(w core.Workspace, _ string) error {
		for range 15 {
			if _, err := w.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "a"}); err != nil {
				return err
			}
		}
		return nil
	},
	"start": func(w core.Workspace, version string) error {
		return errorOf(w.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: "in_progress"}))
	},
	"change": func(w core.Workspace, version string) error {
		return errorOf(w.ChangeItem(core.ItemChange{Number: "1", Version: version, Fields: map[string]any{"title": "changed"}}))
	},
	"write text": func(w core.Workspace, version string) error {
		return errorOf(w.ChangeText(core.TextChange{Number: "1", Type: "iteration", Version: version, Text: "written"}))
	},
	"move 1": func(w core.Workspace, _ string) error { return moveBackAndForth(w, "1") },
	"move 2": func(w core.Workspace, _ string) error { return moveBackAndForth(w, "2") },
	"move many": func(w core.Workspace, _ string) error {
		var asked []core.ItemAsRead
		for _, number := range []string{"1", "2", "3"} {
			item, err := w.ReadItem(core.ItemName{Number: number})
			if err != nil {
				return err
			}
			asked = append(asked, core.ItemAsRead{Number: number, Version: item.Version})
		}
		return errorOf(w.MoveItem(core.ItemMove{Number: "1", Version: asked[0].Version, Others: asked[1:], Iteration: "2"}))
	},
	"close": func(w core.Workspace, _ string) error {
		return errorOf(w.CloseIteration(core.IterationClosing{Number: "1"}))
	},
	"look": func(w core.Workspace, _ string) error {
		_, err := w.ReadBacklog("")
		return errors.Join(err, tellAsACommandDoes(w))
	},
	"start the item": func(w core.Workspace, number string) error {
		w.BringNow("")
		item, err := w.AsItIsHere().ReadItem(core.ItemName{Number: number})
		if err == nil {
			_, err = w.ChangeItemStatus(core.StatusChange{Number: number, Version: item.Version, Status: "in_progress", TakeOver: true})
		}
		return errors.Join(err, tellAsACommandDoes(w))
	},
	"create one": func(w core.Workspace, _ string) error {
		return errorOf(w.CreateStory(core.NewItem{Iteration: "1", Title: "a", AcceptanceCriteria: "a"}))
	},
}

const toldMark = "told: "

func tellAsACommandDoes(w core.Workspace) error {
	for _, one := range w.AlreadyStarted() {
		content, err := json.Marshal(one)
		if err != nil {
			return err
		}
		fmt.Println(toldMark + string(content))
	}
	return w.Told()
}

func moveBackAndForth(w core.Workspace, number string) error {
	for n := range 20 {
		item, err := w.ReadItem(core.ItemName{Number: number})
		if err != nil {
			return err
		}
		if _, err := w.MoveItem(core.ItemMove{Number: number, Version: item.Version, Iteration: []string{"2", "1"}[n%2]}); err != nil {
			return err
		}
	}
	return nil
}

func TestProcessOfARole(t *testing.T) {
	role := roles[os.Getenv(processRole)]
	if role == nil {
		t.Skip("runs only as a process of another test")
	}
	workspace, err := core.OpenWorkspace(".")
	if err != nil {
		t.Fatal(err)
	}
	at, err := strconv.ParseInt(os.Getenv(processStart), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(time.Unix(0, at)))
	if err := role(workspace, os.Getenv(processVersion)); err != nil {
		fmt.Println("refused:", err)
	}
}

// It answers what was refused to each, empty when nothing was.
func runAtOnce(t *testing.T, checkout, version string, names ...string) []string {
	t.Helper()
	at := strconv.FormatInt(time.Now().Add(300*time.Millisecond).UnixNano(), 10)
	processes, outputs := make([]*exec.Cmd, len(names)), make([]strings.Builder, len(names))
	for n, name := range names {
		processes[n] = exec.Command(os.Args[0], "-test.run=^TestProcessOfARole$")
		processes[n].Dir, processes[n].Stdout, processes[n].Stderr = checkout, &outputs[n], os.Stderr
		processes[n].Env = append(os.Environ(), processRole+"="+name, processStart+"="+at, processVersion+"="+version)
		if err := processes[n].Start(); err != nil {
			t.Fatal(err)
		}
	}
	refused := make([]string, len(names))
	for n, process := range processes {
		if err := process.Wait(); err != nil {
			t.Errorf("%s: %v\n%s", names[n], err, outputs[n].String())
		}
		_, refused[n], _ = strings.Cut(outputs[n].String(), "refused: ")
	}
	return refused
}

func newCheckout(t *testing.T) string {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	return gittest.NewCheckout(t, origin)
}

func TestTwoProcessesWritingAtOnceLoseNothingAndGiveNoNumberTwice(t *testing.T) {
	checkout := newCheckout(t)
	if refused := runAtOnce(t, checkout, "", "create project", "create project"); strings.Join(refused, "") != "" {
		t.Fatalf("refused = %q, want both to have the project", refused)
	}
	workspace := openWorkspace(t, checkout)
	createIteration(t, workspace, "First")

	refused := runAtOnce(t, checkout, "", "create stories", "create stories")

	backlog := readBacklog(t, workspace)
	if strings.Join(refused, "") != "" || len(backlog.Iterations[0].Items()) != 30 || len(backlog.Problems) != 0 {
		t.Errorf("refused = %q and backlog = %+v, want the 30 stories", refused, backlog)
	}
	if count := gittest.Git(t, repository(), "rev-list", "--count", "HEAD"); count != "33\n" {
		t.Errorf("commits = %s, want one for each write and the one of the .gitignore", count)
	}
}

func TestTwoProcessesWritingFromTheSameVersionAtOnceOnlyOneSucceeds(t *testing.T) {
	for role, says := range map[string]string{"start": "story 1 is already in progress on laptop, since", "change": "changed since version", "write text": `"text":"written"`} {
		t.Run(role, func(t *testing.T) {
			checkout := newCheckout(t)
			workspace := openWorkspace(t, checkout)
			createProject(t, workspace, "sample")
			createIteration(t, workspace, "First")
			version := createStory(t, workspace, "1", "Story").Version
			if role == "write text" {
				version = readText(t, workspace, core.ItemName{Number: "1", Type: "iteration"}).Version
			}

			refused := runAtOnce(t, checkout, version, role, role)

			if (refused[0] == "") == (refused[1] == "") || !strings.Contains(refused[0]+refused[1], says) {
				t.Errorf("refused = %q, want only one, with the record as it is", refused)
			}
		})
	}
}

func TestTwoProcessesMovingAtOnceLeaveEveryItemOnceInItsIteration(t *testing.T) {
	checkout := newCheckout(t)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	createIteration(t, workspace, "Second")
	for range 4 {
		createStory(t, workspace, "1", "a")
	}

	refused := runAtOnce(t, checkout, "", "move 1", "move 2")

	if strings.Join(refused, "") != "" {
		t.Errorf("refused = %q, want nothing", refused)
	}
	checkOrder(t, workspace, "1, 2, 3, 4", "")
}

func TestClosingAnIterationWhileAStoryIsCreatedInItNeverLeavesItClosedWithAPendingOne(t *testing.T) {
	for range 5 {
		checkout := newCheckout(t)
		workspace := openWorkspace(t, checkout)
		createProject(t, workspace, "sample")
		createIteration(t, workspace, "First")

		refused := runAtOnce(t, checkout, "", "close", "create one")

		iterations, err := workspace.ReadIterations(core.IterationFilter{})
		if err != nil {
			t.Fatal(err)
		}
		held := iterations.Iterations[0]
		if (refused[0] == "") == (refused[1] == "") || (held.Status == "closed") != (held.PendingItems == 0) {
			t.Errorf("refused = %q and iteration = %+v, want only one done", refused, held)
		}
	}
}
