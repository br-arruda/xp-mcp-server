package gitstore_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

func TestOnlyOnMacOSTheGitThatWritesOrExchangesTheRecordsIsToldToWaitForTheDisk(t *testing.T) {
	for name, onMacOS := range map[string]bool{"here": runtime.GOOS == "darwin", "on macOS": true, "elsewhere": false} {
		t.Run(name, func(t *testing.T) {
			if name != "here" {
				gitstore.OnMacOS(t, onMacOS)
			}
			here, _, _ := twoHosts(t)
			var held sync.Mutex
			told := map[string][]string{}
			gittest.BeforeGit(t, "*", func(call *standin.Call) standin.Then {
				var settings []string
				args := call.Args
				for ; len(args) > 1 && args[0] == "-c"; args = args[2:] {
					settings = append(settings, args[1])
				}
				held.Lock()
				defer held.Unlock()
				told[args[0]] = settings
				return standin.GoOn
			})

			mustWrite(t, here.Store, "change", story, titled("changed"))
			here.mustSync(t)

			for _, command := range []string{"add", "commit", "fetch", "push"} {
				settings, isStarted := told[command]
				if !isStarted || !slices.Contains(settings, "core.fsync=committed,reference") {
					t.Errorf("git %s was told %q (started: %v), want what has to be on the disk", command, settings, isStarted)
				}
				methods := slices.DeleteFunc(slices.Clone(settings), func(setting string) bool { return !strings.HasPrefix(setting, "core.fsyncMethod=") })
				if want := map[bool][]string{true: {"core.fsyncMethod=fsync"}}[onMacOS]; !slices.Equal(methods, want) {
					t.Errorf("git %s was told %q of how to write, want %q", command, methods, want)
				}
			}
		})
	}
}

// asGit does what the git at the path does with the call, so that the test goes on once that git ended.
func asGit(call *standin.Call, git string, variables ...string) standin.Then {
	cmd := exec.Command(git, call.Args...)
	cmd.Dir, cmd.Env = call.Dir, append(slices.Clone(call.Env), variables...)
	cmd.Stdin = strings.NewReader(call.ReadInput())
	var said, complained strings.Builder
	cmd.Stdout, cmd.Stderr = &said, &complained
	_ = cmd.Run()
	call.Say(said.String())
	call.Complain(complained.String())
	return standin.Exit(cmd.ProcessState.ExitCode())
}

// confirmations counts how many times the git of xp has the disk confirm what it wrote from now on, in the records and
// in the folder of the check, as git itself counts them.
func confirmations(t *testing.T) (count func() (inTheRecords, inTheCheck int)) {
	t.Helper()
	git, folder := gittest.RealGit(t), t.TempDir()
	var calls atomic.Int32
	gittest.BeforeGit(t, "*", func(call *standin.Call) standin.Then {
		place := "records"
		if strings.Contains(call.Getenv("GIT_DIR")+strings.Join(call.Args, " "), "xp-check") {
			place = "check"
		}
		// xp hands on no variable of git, so what says where to count is given here.
		counted := filepath.Join(folder, fmt.Sprintf("%s-%d", place, calls.Add(1)))
		return asGit(call, git, "GIT_TRACE2_EVENT="+counted)
	})
	return func() (inTheRecords, inTheCheck int) {
		found := map[string]int{}
		files, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			place, _, _ := strings.Cut(file.Name(), "-")
			for _, counted := range regexp.MustCompile(`"category":"fsync","name":"[^"]*","count":(\d+)`).FindAllStringSubmatch(contentOf(t, filepath.Join(folder, file.Name())), -1) {
				times, err := strconv.Atoi(counted[1])
				if err != nil {
					t.Fatal(err)
				}
				found[place] += times
			}
		}
		return found["records"], found["check"]
	}
}

func TestTheDiskConfirmsWhatIsRecordedAndNothingOfTheFolderWhereTheHooksLook(t *testing.T) {
	store, _, _ := withHooks(t)
	count := confirmations(t)

	mustWrite(t, store.WithHooks(false), "without the hooks", story, titled("changed"))
	want, _ := count()
	mustWrite(t, store, "with the hooks", story, titled("changed again"))
	both, inTheCheck := count()

	if inTheRecords := both - want; want == 0 || inTheRecords != want {
		t.Errorf("the disk confirmed %d times what the write recorded, want the %d of a write without hooks, and not none", inTheRecords, want)
	}
	if inTheCheck != 0 {
		t.Errorf("the disk confirmed %d times what is thrown away, want none", inTheCheck)
	}
}

func TestOnMacOSWhatIsTakenFromTheFolderOfTheCommitIsWaitedForOnTheDiskToo(t *testing.T) {
	gitstore.OnMacOS(t, true)
	store, root, _ := withHooks(t)
	byHand(t, root, secondStory, before)
	told := map[string]bool{}
	gittest.BeforeGit(t, "*", func(call *standin.Call) standin.Then {
		if strings.HasPrefix(filepath.ToSlash(call.Dir), filepath.ToSlash(filepath.Join(root, ".git", "xp-commit"))) {
			settings, command, _ := strings.Cut(strings.Join(call.Args, " "), " core.fsyncMethod=fsync ")
			told[strings.Fields(command + " none")[0]] = strings.Contains(settings, "core.fsync=committed,reference")
		}
		return standin.GoOn
	})

	mustWrite(t, store, "change", story, titled("changed"))

	if len(told) != 2 || !told["add"] || !told["commit"] {
		t.Errorf("the gits that take from the folder of the commit, and whether they wait for the disk: %v, want add and commit", told)
	}
}
