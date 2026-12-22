package standin_test

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

// idles makes this binary a process of tests that runs none and waits to be killed.
const idles = "STANDIN_TEST_IDLES"

func TestMain(m *testing.M) {
	os.Exit(standin.During(func() int {
		if os.Getenv(idles) != "" {
			fmt.Println("idle")
			time.Sleep(time.Minute)
			return 0
		}
		return m.Run()
	}))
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
	// A start of a program on a busy Windows runner took more than a second: a stand-in that waited is told by a
	// bound far from both a few starts and the life of what it left, which its test kills when it ends.
	const lasts, waited = 30 * time.Second, 10 * time.Second
	for name, detached := range map[string]bool{"with its output": false, "with no output": true} {
		t.Run(name, func(t *testing.T) {
			left := make(chan int, 1)
			tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
				left <- call.LeaveBehind(standin.Left{For: lasts, Detached: detached})
				return standin.Exit(0)
			})
			cmd := exec.Command(tool)
			cmd.WaitDelay = 100 * time.Millisecond
			start := time.Now()

			_, err := cmd.Output()

			pid := <-left
			if held := errors.Is(err, exec.ErrWaitDelay); held == detached || time.Since(start) > waited {
				t.Errorf("the stand-in ended with %v after %v, want the output held only by the process with its output, and no wait for it", err, time.Since(start))
			}
			if pid == 0 || !lives(pid) {
				t.Errorf("the process %d that was left behind does not live", pid)
			}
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
	// Windows looks which file this is only when it is compared, and by then the path is of another.
	if err != nil || !os.SameFile(before, before) {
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

func TestWhatACallRunsIsStartedByTheStandInWhereItWasCalledWithItsEnvironmentAndItsPath(t *testing.T) {
	ofTheStandIn, ofTheTest := t.TempDir(), t.TempDir()
	answers := func(what string) standin.Play {
		return func(call *standin.Call) standin.Then {
			call.Say(fmt.Sprintf("%s in %s with %s by %d", what, call.Dir, call.Getenv("STANDIN_TEST"), call.Parent))
			return standin.Exit(0)
		}
	}
	other := standin.Program(t, filepath.Join(ofTheStandIn, "other"), answers("the other of the stand-in"))
	standin.Program(t, filepath.Join(ofTheTest, "other"), answers("the other of the test"))
	var said, byPath, by string
	var failed error
	tool := standin.Program(t, filepath.Join(t.TempDir(), "tool"), func(call *standin.Call) standin.Then {
		by = fmt.Sprintf(" by %d", call.PID)
		said, _ = call.Run("other")
		byPath, _ = call.Run(other)
		_, failed = call.Run(filepath.Join(ofTheStandIn, "none"))
		return standin.Exit(0)
	})
	t.Setenv("PATH", ofTheTest)
	folder := t.TempDir()
	cmd := exec.Command(tool)
	cmd.Dir, cmd.Env = folder, []string{"PATH=" + ofTheStandIn, "STANDIN_TEST=first", "STANDIN_TEST=last"}

	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}

	here, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []string{said, byPath} {
		what, where, _ := strings.Cut(got, " in ")
		there, _, _ := strings.Cut(where, " with ")
		if there, err = filepath.EvalSymlinks(there); what != "the other of the stand-in" || there != here || err != nil || !strings.HasSuffix(got, " with last"+by) {
			t.Errorf("what the call ran said %q, want the program of the PATH of the stand-in, in %s, with its environment, started%s", got, here, by)
		}
	}
	if failed == nil {
		t.Error("a program that is not there ran with no error")
	}
}

func TestAStandInThatReadItsInputHandsItToTheProgramThatItBecomes(t *testing.T) {
	folder := t.TempDir()
	real := standin.Program(t, filepath.Join(folder, "real"), func(call *standin.Call) standin.Then {
		call.Say("the program read " + call.ReadInput())
		return standin.Exit(5)
	})
	var read string
	before := standin.Put(t, filepath.Join(folder, "before")).Before(real)
	before.When("", func(call *standin.Call) standin.Then {
		read = call.ReadInput()
		return standin.GoOn
	})
	cmd := exec.Command(before.Path())
	cmd.Stdin = strings.NewReader("one\ntwo\n")

	said, err := cmd.Output()

	if read != "one\ntwo\n" || string(said) != "the program read one\ntwo\n" || cmd.ProcessState.ExitCode() != 5 {
		t.Errorf("the play read %q, and the program said %q and ended with %v, want both to read the input and the status 5", read, said, err)
	}
}

// The lines of the program that the profile of the tests counts are the ones that a test runs in its own process.
func TestACallPlayedInTheTestHandsTheInputOnAndLeavesBehindAsTheProgramDoes(t *testing.T) {
	folder := t.TempDir()
	real := standin.Program(t, filepath.Join(folder, "real"), func(call *standin.Call) standin.Then {
		call.Say("the program read " + call.ReadInput())
		return standin.Exit(5)
	})
	var left int
	before := standin.Put(t, filepath.Join(folder, "before")).Before(real)
	before.When("", func(call *standin.Call) standin.Then {
		// It has to live through the start of the program and of another, which on a busy Windows took more than a second.
		left = call.LeaveBehind(standin.Left{For: time.Minute, IgnoringTheAskToEnd: true, Detached: true})
		call.ReadInput()
		return standin.GoOn
	})

	said, _, status, becomes := standin.CallHereWith("one\n", before.Path())

	alone := standin.Put(t, filepath.Join(folder, "alone")).Before(filepath.Join(folder, "none"))
	alone.When("", func(call *standin.Call) standin.Then {
		call.ReadInput()
		return standin.GoOn
	})
	_, complaint, missing, _ := standin.CallHereWith("one\n", alone.Path())

	if said != "the program read one\n" || status != 5 || becomes != "" {
		t.Errorf("the call said %q, ended with %d and became %q, want what the program said of the input, its status 5, and no other program", said, status, becomes)
	}
	if missing != 98 || !strings.Contains(complaint, "none") {
		t.Errorf("before a program that is not there the call ended with %d and complained %q, want 98 and the program", missing, complaint)
	}
	if left == 0 || left == os.Getpid() || !lives(left) {
		t.Errorf("the process %d that was left behind does not live, or is the test", left)
	}
}

// Windows removes no file that a process still runs, and the folder of a test goes when the test ends.
func TestWhatAStandInLeftBehindEndsWithItsTestAndTheProgramCanBeRemoved(t *testing.T) {
	var left int
	tool := standin.Put(t, filepath.Join(t.TempDir(), "tool"))
	tool.When("", func(call *standin.Call) standin.Then {
		left = call.LeaveBehind(standin.Left{For: time.Minute, IgnoringTheAskToEnd: true, Detached: true})
		return standin.Exit(0)
	})
	run(t, tool.Path())
	before := left != 0 && lives(left)

	tool.Close()

	gone := time.Now().Add(2 * time.Second)
	for lives(left) && time.Now().Before(gone) {
		time.Sleep(10 * time.Millisecond)
	}
	if !before || lives(left) {
		t.Errorf("the process %d that was left behind lived before the stand-in was closed: %v, and lives after it: %v; want it to end with its test", left, before, lives(left))
	}
	if err := os.Remove(tool.Path()); err != nil {
		t.Errorf("the program of the stand-in cannot be removed: %v", err)
	}
}

func TestThePlaysThatManyTestsShare(t *testing.T) {
	folder := t.TempDir()
	touched := filepath.Join(folder, "touched")
	tool := standin.Put(t, filepath.Join(folder, "tool"))
	tool.When("touch", standin.Touch(touched))
	tool.When("take", standin.Take(300*time.Millisecond))
	tool.When("fail", standin.Fail("cut\n", 128))
	tool.When("kill", standin.KillTheCaller)

	start := time.Now()
	stdout, stderr, status := run(t, tool.Path(), "now", "touch", "it")
	if _, err := os.Stat(touched); stdout+stderr != "" || status != 0 || err != nil {
		t.Errorf("Touch: said %q, ended with %d, and the file: %v; want only the file", stdout+stderr, status, err)
	}
	if _, _, status = run(t, tool.Path(), "now", "take", "it"); status != 0 || time.Since(start) < 300*time.Millisecond {
		t.Errorf("Take: ended with %d after %v, want it to take its time and go on", status, time.Since(start))
	}
	if _, stderr, status = run(t, tool.Path(), "now", "fail", "it"); stderr != "cut\n" || status != 128 {
		t.Errorf("Fail: said %q and ended with %d, want its complaint and 128", stderr, status)
	}
	caller := exec.Command(tool.Path())
	caller.Env = append(os.Environ(), "STANDIN_LINGERS_FOR=1m")
	if err := caller.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = caller.Process.Kill() })
	call := standin.Call{Parent: caller.Process.Pid}
	if then := standin.KillTheCaller(&call); then != standin.Exit(1) {
		t.Errorf("KillTheCaller answered %v, want the stand-in to fail", then)
	}
	if err := caller.Wait(); err == nil {
		t.Error("KillTheCaller left the process that called the stand-in to end by itself")
	}
}

func TestACallFindsAVariableByTheNameThatItsSystemKnowsItBy(t *testing.T) {
	env := []string{"Path=first", "OTHER=one", "Path=last"}
	call := standin.Call{Env: env}

	inAnyCase, asWritten := standin.Variable(env, "PATH", true), standin.Variable(env, "PATH", false)

	if inAnyCase != "last" || asWritten != "" || standin.Variable(env, "Path", false) != "last" || call.Getenv("OTHER") != "one" {
		t.Errorf("PATH is %q where a name is in any case and %q where it is not, Path is %q and OTHER is %q; want last, nothing, last and one",
			inAnyCase, asWritten, standin.Variable(env, "Path", false), call.Getenv("OTHER"))
	}
	if got := call.Getenv("PATH"); got != standin.Variable(env, "PATH", runtime.GOOS == "windows") {
		t.Errorf("Getenv(PATH) = %q, want the name in any case only on Windows", got)
	}
}

func TestAProcessOfTestsThatIsKilledLeavesNothingInTheTemporaryFolderOfTheSystem(t *testing.T) {
	temporary := t.TempDir()
	process := exec.Command(os.Args[0])
	process.Env = append(os.Environ(), idles+"=1", "TMPDIR="+temporary, "TMP="+temporary, "TEMP="+temporary)
	says, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	said, _ := bufio.NewReader(says).ReadString('\n')

	err = process.Process.Kill()
	_ = process.Wait()

	left, failed := os.ReadDir(temporary)
	if strings.TrimSpace(said) != "idle" || err != nil || failed != nil || len(left) != 0 {
		t.Errorf("the process said %q and was killed (%v), and left %v (%v), want it idle, killed and nothing left", said, err, left, failed)
	}
}

func TestAStandInThatIsClosedWaitsForThePlaysThatStillRun(t *testing.T) {
	started := make(chan bool)
	ended := false
	tool := standin.Put(t, filepath.Join(t.TempDir(), "tool"))
	tool.When("", func(call *standin.Call) standin.Then {
		close(started)
		call.UntilItIsGone()
		time.Sleep(200 * time.Millisecond)
		ended = true
		return standin.Exit(0)
	})
	cmd := exec.Command(tool.Path())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	<-started

	tool.Close()

	if !ended {
		t.Error("the stand-in was closed while its play still ran")
	}
	_ = cmd.Wait()
}
