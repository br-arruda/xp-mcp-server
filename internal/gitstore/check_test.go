package gitstore_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const ofRepository = "acme/repo/"

// withHooks is sample with the hooks accepted.
func withHooks(t *testing.T) (store gitstore.Store, root, preCommit string) {
	t.Helper()
	return withHooksOf(t, records.LastModel)
}

func withHooksOf(t *testing.T, model int) (store gitstore.Store, root, preCommit string) {
	t.Helper()
	store, root = sampleOf(t, model)
	prepare(t, store, hooksFile, markdownFile)
	gittest.AcceptHooksAsTheyAre(t, root)
	return store.WithHooks(true), root, gittest.FalsePreCommit(t)
}

func checkHooksRefuse(t *testing.T, root string, err error, says ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("it was not refused")
	}
	for _, part := range says {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("the refusal is %q, want %q in it", err, part)
		}
	}
	checkNowhere(t, root, gittest.Secret, err.Error())
}

// checkNowhere looks in what was said and in what git has, also what no commit holds.
func checkNowhere(t *testing.T, root, secret, said string) {
	t.Helper()
	if strings.Contains(said, secret) {
		t.Errorf("the secret is in %q", said)
	}
	for line := range strings.Lines(gittest.Git(t, root, "cat-file", "--batch-all-objects", "--batch-check")) {
		fields := strings.Fields(line)
		if strings.Contains(gittest.Git(t, root, "cat-file", "-p", fields[0]), secret) {
			t.Errorf("the secret is in the %s %s", fields[1], fields[0])
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "xp-check")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("what was checked is still there (%v)", err)
	}
}

func checkHookCalls(t *testing.T, preCommit string, want ...string) {
	t.Helper()
	if got := gittest.HookCalls(t, preCommit); !slices.Equal(got, want) {
		t.Errorf("the hooks were called with\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func key() string { return "-----BEGIN " + "PRIVATE KEY-----\n" }

func TestAWriteThatAHookRefusesChangesNothingAndNamesTheFileTheLineAndTheRule(t *testing.T) {
	for name, test := range map[string]struct {
		text string
		says []string
	}{
		"a secret":             {"\nkey: " + gittest.Secret + "\n", []string{filepath.FromSlash(story) + ":11: ", "rule false-rule", "take it out", "gitleaks:allow"}},
		"a private key":        {"\n" + key(), []string{filepath.FromSlash(story) + ":11: ", "detect-private-key", "take it out", "add the file to an exclude of that hook in .pre-commit-config.yaml, and run xp setup --only hooks,"}},
		"a large file":         {strings.Repeat("a\n", 300*1024), []string{filepath.FromSlash("sample/stories/S002.md") + ": the file has 600 KB, more than the 500 KB"}},
		"a hook of the person": {"\nFOREIGN\n", []string{"the hook of-the-person says:\n" + ofRepository + story + " is foreign"}},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			was := commits(t, root)
			file := story
			if name == "a large file" {
				// Only a new one is refused.
				file = "sample/stories/S002.md"
			}

			err := write(store, "more", file, before+test.text)

			checkHooksRefuse(t, root, err, append(test.says, "so nothing was written")...)
			checkContent(t, root, story, before)
			checkStatus(t, root, "")
			if now := commits(t, root); !slices.Equal(now, was) {
				t.Errorf("there is a commit more: %v", now)
			}
		})
	}
}

func TestWhatAHookOfThePersonSaysIsLeftOutBesideASecret(t *testing.T) {
	store, root, _ := withHooks(t)

	err := write(store, "more", story, before+"FOREIGN "+gittest.Secret+"\n")

	checkHooksRefuse(t, root, err, "false-rule")
	if strings.Contains(err.Error(), "of-the-person") {
		t.Errorf("the refusal is %q, want no output that could show the secret", err)
	}
}

func TestAWriteIsCommittedAsTheHooksCorrectItAndWhatOnlyComplainsRefusesNothing(t *testing.T) {
	store, root, preCommit := withHooks(t)

	mustWrite(t, store, "more", story, before+"more  \nCOMPLAINT\n")

	checkContent(t, root, story, before+"more\nCOMPLAINT\n")
	checkCommits(t, root, "more M "+story)
	checkStatus(t, root, "")
	call := "run " + ofRepository + story
	checkHookCalls(t, preCommit, call, call, call)
}

func configureHooks(t *testing.T, root, text string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(root, hooksFile), text+"\n")
	gittest.Git(t, root, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--all", "--message", "the hooks of the person")
	gittest.AcceptHooksAsTheyAre(t, root)
}

func TestTheConfigurationOfGitAndOfGitleaksOfThePersonChangesNothingInTheCheck(t *testing.T) {
	for name, set := range map[string]func(t *testing.T){
		"in their file": func(t *testing.T) {
			config := filepath.Join(t.TempDir(), "gitconfig")
			gittest.WriteFile(t, config, "[color]\n\tui = always\n\tdiff = always\n")
			t.Setenv("GIT_CONFIG_GLOBAL", config)
		},
		"in the environment": func(t *testing.T) {
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "color.diff")
			t.Setenv("GIT_CONFIG_VALUE_0", "always")
		},
		"for gitleaks":                     func(t *testing.T) { t.Setenv("GITLEAKS_CONFIG", "/mine.toml") },
		"for gitleaks, in the environment": func(t *testing.T) { t.Setenv("GITLEAKS_CONFIG_TOML", "[allowlist]") },
	} {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			set(t)

			checkHooksRefuse(t, root, write(store, "more", story, before+gittest.Secret+"\n"), filepath.FromSlash(story)+":10: ", "false-rule")
		})
	}
}

func TestWhatIsCommittedWasSeenByEverySearch(t *testing.T) {
	for name, test := range map[string]struct{ configuration, text string }{
		"after a correction":            {"fail_fast: true", before + "TIDY\n"},
		"after the correction shows it": {"repos: []", before + strings.Replace(gittest.Secret, "-", "-TIDY", 1) + "\n"},
		"after a complaint":             {"fail_fast: true\n# complaints: first", before + "COMPLAINT\n"},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			configureHooks(t, root, test.configuration)
			text := test.text
			if !strings.Contains(text, "-TIDY") {
				text += gittest.Secret + "\n"
			}

			checkHooksRefuse(t, root, write(store, "more", story, text), "false-rule")
			checkContent(t, root, story, before)
		})
	}
}

func TestACorrectionOfAHookOfThePersonThatChangesWhatXPReadsRefusesTheWrite(t *testing.T) {
	store, root, _ := withHooks(t)

	err := write(store, "more", story, strings.Replace(before, "# a", "# aTIDY", 1))

	checkHooksRefuse(t, root, err, "changes in "+ofRepository+story+" what xp reads there; correct it in .pre-commit-config.yaml, and run xp setup --only hooks,", "nothing was written")
	checkContent(t, root, story, before)
}

func TestWithFailFastACorrectionAndAComplaintRefuseNothing(t *testing.T) {
	store, root, _ := withHooks(t)
	configureHooks(t, root, "fail_fast: true\n# complaints: first")

	mustWrite(t, store, "more", story, before+"TIDYmore  \nCOMPLAINT\n")

	checkContent(t, root, story, before+"more\nCOMPLAINT\n")
}

func TestAHookThatPassesWithMoreToSayRefusesNothing(t *testing.T) {
	store, root, _ := withHooks(t)
	configureHooks(t, root, "verbose: true")

	mustWrite(t, store, "more", story, before+"more  \n")

	checkContent(t, root, story, before+"more\n")
	checkHooksRefuse(t, root, write(store, "more", story, before+gittest.Secret+"\n"), "false-rule")
}

func TestWhatACheckThatWasKilledLeftIsTakenOutAlsoWithNoHooks(t *testing.T) {
	store, root := sample(t)
	left := filepath.Join(root, ".git", "xp-check")
	gittest.WriteFile(t, filepath.Join(left, "S001.md"), gittest.Secret)

	mustWrite(t, store, "more", story, before+"more\n")

	if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("what was refused is still there (%v)", err)
	}
}

func TestTheTextIsWrittenUncorrectedWhenTheCorrectionWouldChangeWhatXPReads(t *testing.T) {
	store, root, _ := withHooks(t)
	text := strings.Replace(before, "status: pending\n", "status: pending\norigin: |\n  a\n   \n  b\n", 1)

	mustWrite(t, store, "more", story, text)

	checkContent(t, root, story, text)
}

func TestOnlyTheFilesOfTheWriteAreCheckedAndNotWhatIsRemoved(t *testing.T) {
	store, root, preCommit := withHooks(t)
	byHand(t, root, "sample/stories/notes.md", gittest.Secret)
	gittest.WriteFile(t, filepath.Join(root, "notes.txt"), gittest.Secret)

	if err := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
		_, err := fs.ReadFile(tree, story)
		return gitstore.Change{Message: "remove", Removed: []string{story}}, err
	}, noAnswer); err != nil {
		t.Fatal(err)
	}

	checkHookCalls(t, preCommit)
	mustWrite(t, store, "more", "sample/stories/S003.md", before)
	checkHookCalls(t, preCommit, "run "+ofRepository+"sample/stories/S003.md")
}

func TestASecretThatWasAlreadyCommittedRefusesNoOtherChangeOfItsFile(t *testing.T) {
	store, _, _ := withHooks(t)
	text := before + "\n" + gittest.Secret + "\n"
	mustWrite(t, store.WithHooks(false), "old", story, text)

	mustWrite(t, store, "more", story, text+"more\n")
}

func TestWhatWasChangedByHandIsCheckedBeforeXPCommitsIt(t *testing.T) {
	store, root, _ := withHooks(t)
	byHand(t, root, story, before+"\nby hand "+gittest.Secret+"\n")
	other := "sample/stories/S002.md"

	checkHooksRefuse(t, root, write(store, "other", other, before), filepath.Join(root, ofRepository, story)+":11: ", "changed by hand", "take it out")
	if err := store.Read(func(tree fs.FS) error { _, err := fs.ReadFile(tree, story); return err }); err != nil {
		t.Errorf("Read() error = %v", err)
	}
	byHand(t, root, story, before+"\nby hand "+gittest.Secret+" gitleaks:allow  \n")
	mustWrite(t, store, "other", other, before)

	checkContent(t, root, story, before+"\nby hand "+gittest.Secret+" gitleaks:allow\n")
	checkCommits(t, root, "other A "+other, "sample it01: S001 changed by hand M "+story)
	checkStatus(t, root, "")
}

func TestWhatThePersonSavesWhileTheHooksRunIsNotLostNorCommittedUnseen(t *testing.T) {
	store, root, preCommit := withHooks(t)
	byHand(t, root, story, before+"by hand\n")
	file := filepath.Join(root, ofRepository, story)
	var once sync.Once
	gittest.DuringTheHooks(t, preCommit, func(*standin.Call) { once.Do(func() { addByHand(t, file, "later  \n") }) })

	mustWrite(t, store, "other", "sample/stories/S002.md", before)

	checkContent(t, root, story, before+"by hand\nlater\n")
	checkStatus(t, root, "")
}

func TestARootFileChangedByHandIsCheckedAndTheDefaultIsNot(t *testing.T) {
	store, root, preCommit := withHooks(t)
	gittest.WriteFile(t, filepath.Join(root, ".gitignore"), gittest.Secret+"\n")

	checkHooksRefuse(t, root, write(store, "more", story, before+"more\n"), filepath.Join(root, ".gitignore")+":1: ")

	if err := os.Remove(filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	gittest.HookCalls(t, preCommit)
	mustWrite(t, store, "more", story, before+"more\n")
	checkHookCalls(t, preCommit, "run "+ofRepository+story)
}

func TestAConfigurationThatThePersonIgnoresCountsAndIsCommittedByNobody(t *testing.T) {
	store, root := sample(t)
	gittest.WriteFile(t, filepath.Join(root, ".git/info/exclude"), hooksFile+"\n"+markdownFile+"\n")
	if done, err := store.Prepare(); err != nil || len(done.Ignored) != 2 {
		t.Fatalf("Prepare() = %+v (%v), want the two files ignored", done, err)
	}
	store = store.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, root)
	gittest.FalsePreCommit(t)

	checkHooksRefuse(t, root, write(store, "more", story, before+gittest.Secret+"\n"), "false-rule")
	mustWrite(t, store, "more", story, before+"more  \n")

	checkContent(t, root, story, before+"more\n")
	if held := gittest.Git(t, root, "ls-files", hooksFile, markdownFile); held != "" {
		t.Errorf("git has %q, want none of what the person ignores", held)
	}
}

func TestHooksThatWereNotAcceptedAreNotCalled(t *testing.T) {
	store, _, preCommit := withHooks(t)

	mustWrite(t, store.WithHooks(false), "more", story, before+gittest.Secret+"  \n")

	checkHookCalls(t, preCommit)
}

func TestHooksThatCannotRunRefuseTheWriteWithTheReasonAndTheWayOut(t *testing.T) {
	for name, test := range map[string]struct {
		spoil func(t *testing.T, root, preCommit string)
		says  string
	}{
		"no network":    {func(t *testing.T, _, preCommit string) { gittest.WriteFile(t, filepath.Join(preCommit, "broken"), "") }, "no network"},
		"no pre-commit": {func(t *testing.T, _, preCommit string) { t.Setenv("PATH", onlyGit(t)) }, "https://pre-commit.com/#install"},
		"no configuration": {func(t *testing.T, root, _ string) {
			if err := os.Remove(filepath.Join(root, hooksFile)); err != nil {
				t.Fatal(err)
			}
		}, "no configuration"},
		"they never agree": {func(t *testing.T, _, preCommit string) {
			gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) { addByHand(t, filepath.Join(call.Dir, ofRepository, story), "x \n") })
		}, "go on changing the files, each time that they run; correct them in .pre-commit-config.yaml, and run xp setup --only hooks,"},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withHooks(t)
			test.spoil(t, root, preCommit)

			err := write(store, "more", story, before+"more\n")

			checkHooksRefuse(t, root, err, test.says, "could not run, so nothing was written", "xp setup --only hooks writes and downloads", "only with the yes of the person: xp setup --only hooks --decline-hooks")
			checkContent(t, root, story, before)
			mustWrite(t, store.WithHooks(false), "more", story, before+"more\n")
		})
	}
}

func TestHooksThatTakeTooLongRefuseTheWriteAndTheAdviceIsToTryAgain(t *testing.T) {
	for name, test := range map[string]struct {
		limit int
		play  func(t *testing.T, call *standin.Call, run int32)
		says  string
	}{
		"the first run": {100, func(_ *testing.T, call *standin.Call, _ int32) { call.Sleep(20 * time.Second) }, "100ms"},
		"each time is short but not all": {1500, func(t *testing.T, call *standin.Call, _ int32) {
			addByHand(t, filepath.Join(call.Dir, ofRepository, story), "x \n")
			call.Sleep(500 * time.Millisecond)
		}, "1.5s"},
		"after one that ended and what was changed meanwhile": {1500, func(t *testing.T, call *standin.Call, run int32) {
			if run > 1 {
				call.Sleep(20 * time.Second)
			}
		}, "1.5s"},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withHooks(t)
			gitstore.HooksTakeOnly(t, test.limit)
			var runs atomic.Int32
			gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) {
				run := runs.Add(1)
				if run == 1 && strings.HasPrefix(name, "after") {
					byHand(t, root, secondStory, before)
				}
				test.play(t, call, run)
			})

			err := write(store, "more", story, before+"more\n")

			checkHooksRefuse(t, root, err, "the hooks did not end in the "+test.says+" that they have, so nothing was written; the machine may be busy, so try again")
			if strings.Contains(err.Error(), "xp setup") || strings.Contains(err.Error(), "download") {
				t.Errorf("the refusal is %q, want no other advice", err)
			}
			checkContent(t, root, story, before)
		})
	}
}

func TestTheLimitOfTheHooksCountsOnlyTheTimeThatTheyRun(t *testing.T) {
	store, root, _ := withHooks(t)
	gitstore.HooksTakeOnly(t, 2000)
	// What git does under the lock before the hooks takes as long as a loaded machine may.
	gittest.BeforeGit(t, "--allow-empty --message", standin.Take(3*time.Second))

	mustWrite(t, store, "more", story, before+"more  \n")

	checkContent(t, root, story, before+"more\n")
}

func TestTheLimitOfTheHooksIsOneForAllThatIsCheckedUnderTheLockOfTheRecordsAndNoLonger(t *testing.T) {
	const other = "sample/stories/S002.md"
	change := func(fs.FS) (gitstore.Change, error) {
		return gitstore.Change{Message: "other", Files: []records.File{{Path: other, Content: []byte(before)}}}, nil
	}
	for name, test := range map[string]struct {
		write func(gitstore.Store) error
		check func(t *testing.T, root string, err error)
	}{
		"under it": {func(s gitstore.Store) error { return s.Create("sample", change, noAnswer) }, func(t *testing.T, root string, err error) {
			checkHooksRefuse(t, root, err, "the hooks did not end in the 3.5s that they have, so nothing was written")
			// What was changed by hand was checked in time, and left too little for the write.
			checkCommits(t, root, "sample it01: S001 changed by hand M "+story)
		}},
		"outside it": {func(s gitstore.Store) error { return s.Write("sample", change, noAnswer) }, func(t *testing.T, root string, err error) {
			if err != nil {
				t.Errorf("Write() error = %v, want each run to have the whole limit", err)
			}
			checkCommits(t, root, "other A "+other, "sample it01: S001 changed by hand M "+story)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withHooks(t)
			byHand(t, root, story, before+"by hand\n")
			gitstore.HooksTakeOnly(t, 3500)
			gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) { call.Sleep(2 * time.Second) })

			err := test.write(store)

			test.check(t, root, err)
			checkHookCalls(t, preCommit, "run "+ofRepository+story, "run "+ofRepository+other)
		})
	}
}

func onlyGit(t *testing.T) string {
	t.Helper()
	// Only a stand-in is a git apart from the other programs of the machine: on Windows a link to it does not run.
	return filepath.Dir(gittest.GitOfItsOwn(t, t.TempDir()))
}

func withHooksAndARemoteThatHangs(t *testing.T) (here host, fetches *atomic.Int32) {
	t.Helper()
	here, _, _ = twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	here.mustSync(t)
	gitstore.FetchRecently(t)
	gittest.FalsePreCommit(t)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	return here, countFetches(t, hang)
}

// changeByHandWhatTheHooksRefuse leaves in the story what no hook lets into a commit.
func changeByHandWhatTheHooksRefuse(t *testing.T, h host) {
	t.Helper()
	byHand(t, h.root, story, before+"\n"+gittest.Secret+"\n")
}

func TestWhileAHookHoldsWhatWasChangedByHandOnlyOneCommandWaitsForARemoteThatHangs(t *testing.T) {
	here, fetches := withHooksAndARemoteThatHangs(t)
	changeByHandWhatTheHooksRefuse(t, here)

	for range 2 {
		checkSays(t, here.ExchangeNow(), 0, "false-rule")
	}

	if fetches.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", fetches.Load())
	}
}

func TestInAPauseWhatTheHooksHeldIsToldOfNoMoreOnceItIsCorrected(t *testing.T) {
	here, fetches := withHooksAndARemoteThatHangs(t)
	changeByHandWhatTheHooksRefuse(t, here)
	checkSays(t, here.ExchangeNow(), 0, "false-rule")

	byHand(t, here.root, story, before)
	mustWrite(t, here.Store, "more", story, titled("more"))

	checkSays(t, here.Exchange(), 1, "the remote did not answer in 2s")
	if fetches.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", fetches.Load())
	}
}

func TestInAPauseThatBeganWithARefusalOfTheHooksANewOneIsToldOfAfterTheFirstIsCorrected(t *testing.T) {
	here, fetches := withHooksAndARemoteThatHangs(t)
	changeByHandWhatTheHooksRefuse(t, here)
	checkSays(t, here.ExchangeNow(), 0, "false-rule")
	byHand(t, here.root, story, before)
	checkSays(t, here.ExchangeNow(), 0, "the remote did not answer in 2s")
	changeByHandWhatTheHooksRefuse(t, here)

	checkSays(t, here.ExchangeNow(), 0, "false-rule")

	if fetches.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", fetches.Load())
	}
}

func TestInAPauseAFailureHereThatPassedIsToldOfNoMore(t *testing.T) {
	here, _ := withHooksAndARemoteThatHangs(t)
	changeByHandWhatTheHooksRefuse(t, here)
	checkSays(t, here.ExchangeNow(), 0, "false-rule")
	var passed atomic.Bool
	gittest.BeforeGit(t, "status", func(call *standin.Call) standin.Then {
		if passed.Load() {
			return standin.GoOn
		}
		return standin.Fail("it failed once\n", 1)(call)
	})
	checkSays(t, here.ExchangeNow(), 0, "it failed once")
	passed.Store(true)

	checkSays(t, here.Exchange(), 0, "false-rule")
}

func TestAfterAPauseTheRemoteIsTriedAgainAndARefusalOfTheHooksThatWasCorrectedIsToldOfNoMore(t *testing.T) {
	here, fetches := withHooksAndARemoteThatHangs(t)
	changeByHandWhatTheHooksRefuse(t, here)
	checkSays(t, here.ExchangeNow(), 0, "false-rule")
	passes(t, here, 30*time.Second)
	checkSays(t, here.ExchangeNow(), 0, "false-rule")
	passes(t, here, 31*time.Second)
	byHand(t, here.root, story, before)

	checkSays(t, here.Exchange(), 0, "the remote did not answer in 2s")

	if fetches.Load() != 2 {
		t.Errorf("they went to the remote %d times, want 2", fetches.Load())
	}
}

// passes has the last command at the remote be of so long before.
func passes(t *testing.T, h host, long time.Duration) {
	t.Helper()
	file := filepath.Join(h.root, ".git", "xp-exchange")
	var left map[string]any
	if err := json.Unmarshal([]byte(contentOf(t, file)), &left); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Fetched", "PausedUntil"} {
		at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(left[name]))
		if err != nil {
			t.Fatal(err)
		}
		left[name] = at.Add(-long)
	}
	content, err := json.Marshal(left)
	if err != nil {
		t.Fatal(err)
	}
	gittest.WriteFile(t, file, string(content))
}

func TestASyncSendsNothingWhileASecretIsInAFileChangedByHandAndTheNextWriteSendsAll(t *testing.T) {
	here, _, remote := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	here.mustSync(t)
	gitstore.FetchRecently(t)
	gittest.FalsePreCommit(t)
	was := gittest.Git(t, remote, "rev-parse", "main")
	byHand(t, here.root, story, before+"\n"+gittest.Secret+"\n")

	out := here.Sync()

	checkHooksRefuse(t, here.root, errors.New(out.Reason), filepath.FromSlash(story)+":11: ", "false-rule")
	if now := gittest.Git(t, remote, "rev-parse", "main"); now != was {
		t.Error("something was sent")
	}
	byHand(t, here.root, story, before)
	mustWrite(t, here.Store, "more", story, titled("more"))
	if out := here.Exchange(); out.Waiting > 0 || out.Reason != "" {
		t.Errorf("after the correction Exchange() = %+v, want all sent", out)
	}
}

func TestTheConclusionOfAMergeChecksWhatThisHostBringsAndNotWhatArrived(t *testing.T) {
	here, there, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	gittest.FalsePreCommit(t)
	arrived := titled("there") + "\narrived " + gittest.Secret + "\n"
	mustWrite(t, there.Store, "there", story, arrived)
	there.mustSync(t)
	mustWrite(t, here.Store, "here", story, titled("here"))
	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Fatalf("Sync() = %+v, want a conflict", out)
	}

	byHand(t, here.root, story, arrived+"\nsolved "+key())
	out := here.Sync()
	if out.Concluded || !strings.Contains(out.Reason, "detect-private-key") {
		t.Errorf("Sync() = %+v, want the private key refused", out)
	}
	byHand(t, here.root, story, arrived+"\nsolved  \n")
	if out := here.Sync(); !out.Concluded || out.Reason != "" {
		t.Errorf("Sync() = %+v, want the merge concluded", out)
	}
	checkContent(t, here.root, story, arrived+"\nsolved\n")
	checkStatus(t, here.root, "")
}

// addByHand adds to the end of a file, as a person who saves it meanwhile.
func addByHand(t *testing.T, file, more string) {
	t.Helper()
	content, err := os.ReadFile(file)
	if err == nil {
		err = os.WriteFile(file, append(content, more...), 0o600)
	}
	if err != nil {
		t.Error(err)
	}
}
