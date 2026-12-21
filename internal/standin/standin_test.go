package standin_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestMain(m *testing.M) {
	os.Exit(standin.Main(m))
}

// run calls the program as xp would, and answers what it said and the status that it ended with.
func run(t *testing.T, path string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out, failure strings.Builder
	cmd := exec.Command(path, args...)
	cmd.Stdout, cmd.Stderr = &out, &failure
	err := cmd.Run()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		t.Fatal(err)
	}
	return out.String(), failure.String(), cmd.ProcessState.ExitCode()
}

func TestAStandInSaysWhatTheTestTellsItAndEndsWithTheStatusThatItGives(t *testing.T) {
	var seen standin.Call
	tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
		seen = *call
		call.Say("said " + strings.Join(call.Args, ","))
		call.Complain("complained " + call.Getenv("STANDIN_TEST"))
		return standin.Exit(3)
	})
	t.Setenv("STANDIN_TEST", "of the test")
	folder := t.TempDir()
	t.Chdir(folder)

	stdout, stderr, status := run(t, tool, "one", "two words")

	if stdout != "said one,two words" || stderr != "complained of the test" || status != 3 {
		t.Errorf("the stand-in said %q and %q and ended with %d, want what the test told it and 3", stdout, stderr, status)
	}
	if here, err := os.Getwd(); err != nil || seen.Dir != here || seen.Program != tool || seen.PID == 0 || seen.Parent != os.Getpid() {
		t.Errorf("the call was %+v, want it in %s (%v), by the path %s, from the process %d", seen, here, err, tool, os.Getpid())
	}
}

func TestAStandInHasTheNameThatTheSystemRunsAndIsAFileOfItsOwn(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder)
	ends := func(*standin.Call) standin.Then { return standin.Exit(0) }

	tool := standin.Program(t, filepath.Join(folder, "tool"), ends)
	other := standin.Program(t, filepath.Join(folder, "other"), ends)

	found, err := exec.LookPath("tool")
	if err != nil || found != tool {
		t.Errorf("LookPath(tool) = %q, %v, want the stand-in %s", found, err, tool)
	}
	first, err := os.Stat(tool)
	second, otherErr := os.Stat(other)
	if err != nil || otherErr != nil || os.SameFile(first, second) {
		t.Errorf("the two stand-ins are one file (%v, %v), want each to be replaced as a program is", err, otherErr)
	}
}

func TestAStandInBeforeAProgramBecomesItWithTheSameArguments(t *testing.T) {
	folder := t.TempDir()
	real := standin.Program(t, filepath.Join(folder, "real"), func(call *standin.Call) standin.Then {
		call.Say(call.Program + " " + strings.Join(call.Args, ","))
		return standin.Exit(4)
	})
	before := standin.Put(t, filepath.Join(folder, "before")).Before(real)
	played := 0
	before.When("", func(*standin.Call) standin.Then { played++; return standin.GoOn })

	stdout, stderr, status := run(t, before.Path(), "one", "two words")

	if want := real + " one,two words"; stdout != want || stderr != "" || status != 4 || played != 1 {
		t.Errorf("the stand-in before a program said %q and %q and ended with %d after %d plays, want %q from the program, its status 4 and one play",
			stdout, stderr, status, played, want)
	}
}

func TestAStandInPlaysOnlyForItsWordsTheLastPlayFirstUntilOneEndsIt(t *testing.T) {
	const real = "the real one"
	before := standin.Put(t, filepath.Join(t.TempDir(), "before")).Before(real)
	var order []string
	before.When("fetch", func(*standin.Call) standin.Then { order = append(order, "first"); return standin.GoOn })
	forget := before.When("fetch", func(*standin.Call) standin.Then { order = append(order, "second"); return standin.GoOn })
	before.When("push --quiet", func(call *standin.Call) standin.Then {
		call.Complain("refused\n")
		return standin.Exit(128)
	})
	check := func(args, want string) {
		t.Helper()
		order = nil
		stdout, stderr, status, becomes := standin.CallHere(before.Path(), strings.Fields(args)...)
		if got := strings.Join([]string{stdout, stderr, strconv.Itoa(status), becomes, strings.Join(order, ",")}, "|"); got != want {
			t.Errorf("before %q: %q, want %q", args, got, want)
		}
	}

	check("-c a=b fetch origin", "||0|"+real+"|second,first")
	check("-c a=b status", "||0|"+real+"|")
	check("-c a=b push --quiet origin", "|refused\n|128||")
	check("-c a=b push origin --quiet", "||0|"+real+"|")
	check("-c a=b fetching the fetched", "||0|"+real+"|")
	check("fetch origin", "||0|"+real+"|")
	check("-c a=b fetch", "||0|"+real+"|")

	forget()
	check("-c a=b fetch origin", "||0|"+real+"|first")
}

func TestAPlayThatWaitsEndsWhenItsStandInIsKilled(t *testing.T) {
	slept := make(chan bool, 2)
	tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
		slept <- call.Sleep(10 * time.Millisecond)
		slept <- call.Sleep(time.Minute)
		return standin.Exit(0)
	})
	cmd := exec.Command(tool)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if whole := <-slept; !whole {
		t.Error("a sleep of a stand-in that lives was cut")
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	select {
	case whole := <-slept:
		if whole {
			t.Error("the sleep of a stand-in that was killed went to its end")
		}
	case <-time.After(10 * time.Second):
		t.Error("the play still sleeps 10 seconds after its stand-in was killed")
	}
}

func TestAStandInLeavesBehindAProcessThatOutlivesItAndHoldsItsOutputOnlyWhenTold(t *testing.T) {
	for name, detached := range map[string]bool{"with its output": false, "with no output": true} {
		t.Run(name, func(t *testing.T) {
			left := make(chan int, 1)
			tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
				left <- call.LeaveBehind(standin.Left{For: 2 * time.Second, Detached: detached})
				return standin.Exit(0)
			})
			cmd := exec.Command(tool)
			cmd.WaitDelay = 100 * time.Millisecond
			start := time.Now()

			_, err := cmd.Output()

			pid := <-left
			if held := errors.Is(err, exec.ErrWaitDelay); held == detached || time.Since(start) > time.Second {
				t.Errorf("the stand-in ended with %v after %v, want the output held only by the process with its output, and no wait for it", err, time.Since(start))
			}
			process, err := os.FindProcess(pid)
			if err != nil || pid == 0 {
				t.Fatalf("the process left behind is %d: %v", pid, err)
			}
			if !lives(process) {
				t.Errorf("the process %d that was left behind does not live", pid)
			}
			_ = process.Kill()
		})
	}
}

func TestAStandInMovesAsAnInstallationReplacesAProgram(t *testing.T) {
	folder := t.TempDir()
	path := standin.Program(t, filepath.Join(folder, "tool"), func(call *standin.Call) standin.Then {
		call.Say("old")
		return standin.Exit(0)
	})
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	next := standin.Put(t, filepath.Join(folder, "tool.next"))
	next.When("", func(call *standin.Call) standin.Then {
		call.Say("new")
		return standin.Exit(0)
	})
	next.MoveTo(filepath.Join(folder, "tool"))

	after, err := os.Stat(path)
	if err != nil || os.SameFile(before, after) || next.Path() != path {
		t.Errorf("the program at %s is the same file (%v), or the stand-in is at %s", path, err, next.Path())
	}
	if stdout, _, status := run(t, path); stdout != "new" || status != 0 {
		t.Errorf("the program that was put in place said %q and ended with %d, want the new one", stdout, status)
	}
}

func TestAStandInWhoseTestIsOverFailsAndSaysSo(t *testing.T) {
	folder := t.TempDir()
	var tool string
	t.Run("over", func(t *testing.T) {
		tool = standin.Program(t, filepath.Join(folder, "tool"), func(*standin.Call) standin.Then { return standin.Exit(0) })
	})

	_, stderr, status, _ := standin.CallHere(tool)

	if status != 99 || !strings.Contains(stderr, tool+": the test that put it there did not answer") {
		t.Errorf("the stand-in of a test that is over said %q and ended with %d, want it to say that no test answered and 99", stderr, status)
	}
}

func TestAProgramThatNoTestToldWhatToDoFailsAndSaysSo(t *testing.T) {
	tool := filepath.Join(t.TempDir(), "tool")

	_, stderr, status, _ := standin.CallHere(tool)

	if status != 98 || !strings.Contains(stderr, tool+": no test told it what to do") {
		t.Errorf("a stand-in with nothing beside it said %q and ended with %d, want it to say that no test told it and 98", stderr, status)
	}
}
