package gitstore_test

import (
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const otherHooks = "repos: [other]\n"

func asksForSetup(root string) []string {
	return []string{"the files at the root of the records", "are not the ones that the person accepted on this machine", "run xp setup --only hooks,", "the person decides"}
}

func TestHooksThatThePersonDidNotAcceptRunForNoWriteAndAReadingGoesOn(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, root string){
		"another file at the root": func(t *testing.T, root string) {
			gittest.WriteFile(t, filepath.Join(root, ".markdownlint-cli2.cjs"), "run()\n")
			gittest.Git(t, root, "add", ".markdownlint-cli2.cjs")
		},
		"a file at the root that is gone": func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, markdownFile)); err != nil {
				t.Fatal(err)
			}
		},
		"changed by hand": func(t *testing.T, root string) { gittest.WriteFile(t, filepath.Join(root, hooksFile), otherHooks) },
		"changed and committed": func(t *testing.T, root string) {
			configureHooks(t, root, otherHooks)
			gittest.WriteFile(t, filepath.Join(root, ".git/xp-hooks", hooksFile), "repos: []\n")
		},
		"accepted with no text kept": func(t *testing.T, root string) {
			if err := os.RemoveAll(filepath.Join(root, ".git/xp-hooks")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withHooks(t)
			change(t, root)
			was := commits(t, root)

			// A removal has nothing for the hooks to see, and is a write all the same.
			removed := store.Write("sample", func(tree fs.FS) (gitstore.Change, error) {
				_, err := fs.ReadFile(tree, story)
				return gitstore.Change{Message: "remove", Removed: []string{story}}, err
			}, noAnswer)
			byHand(t, root, story, before+"by hand\n")
			written := write(store, "more", "sample/stories/S003.md", before)

			checkHooksRefuse(t, root, removed, asksForSetup(root)...)
			checkHooksRefuse(t, root, written, asksForSetup(root)...)
			if now := commits(t, root); len(now) != len(was) {
				t.Errorf("there are commits more: %v", now)
			}
			if err := store.Read(func(tree fs.FS) error { _, err := fs.ReadFile(tree, story); return err }); err != nil {
				t.Errorf("Read() error = %v", err)
			}
			checkHookCalls(t, preCommit)

			gittest.AcceptHooksAsTheyAre(t, root)
			mustWrite(t, store, "more", "sample/stories/S003.md", before)
			checkCommits(t, root, "more A sample/stories/S003.md", "sample it01: S001 changed by hand M "+story)
		})
	}
}

func TestASyncBringsTheHooksOfAnotherHostAndWhatIsNewAndSendsNothingThatWasNotChecked(t *testing.T) {
	here, there, remote := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	preCommit := gittest.FalsePreCommit(t)
	configureHooks(t, there.root, otherHooks)
	there.mustSync(t)

	here.mustSync(t)

	checkContent(t, here.root, "../../"+hooksFile, otherHooks+"\n")
	checkHooksRefuse(t, here.root, write(here.Store, "more", story, titled("more")), asksForSetup(here.root)...)

	byHand(t, here.root, story, titled("by hand"))
	mustWrite(t, there.Store, "there", "sample/stories/S003.md", before)
	there.mustSync(t)
	was := gittest.Git(t, remote, "rev-parse", "main")
	for range 2 {
		out := here.Sync()
		checkSays(t, out, 0, asksForSetup(here.root)...)
		if !out.ByHand {
			t.Errorf("Sync() = %+v, want it to tell that what waits was changed by hand", out)
		}
	}
	if !here.has("sample/stories/S003.md") || gittest.Git(t, remote, "rev-parse", "main") != was {
		t.Error("what is new is not here, or something was sent")
	}
	checkHookCalls(t, preCommit)

	gittest.AcceptHooksAsTheyAre(t, here.root)
	here.mustSync(t)
	there.mustSync(t)
	checkContent(t, there.root, story, titled("by hand"))
}

func TestInAPauseTheHooksThatThePersonAcceptedAreAskedForNoMore(t *testing.T) {
	here, _, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	here.mustSync(t)
	gittest.FalsePreCommit(t)
	gittest.WriteFile(t, filepath.Join(here.root, hooksFile), otherHooks)
	gitstore.NetworkTakesOnly(t, 2*time.Second)
	fetches := countFetches(t, hang)
	checkSays(t, here.ExchangeNow(), 0, asksForSetup(here.root)...)

	gittest.AcceptHooksAsTheyAre(t, here.root)

	checkSays(t, here.ExchangeNow(), 1, "the remote did not answer in 2s")
	if fetches.Load() != 1 {
		t.Errorf("they went to the remote %d times, want 1", fetches.Load())
	}
}

func TestAMergeThatBringsOtherHooksIsConcludedOnlyWithThemAccepted(t *testing.T) {
	here, there, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	preCommit := gittest.FalsePreCommit(t)
	mustWrite(t, there.Store, "there", story, titled("there"))
	configureHooks(t, there.root, otherHooks)
	there.mustSync(t)
	mustWrite(t, here.Store, "here", story, titled("here"))
	if out := here.Sync(); len(out.Conflicts) != 1 {
		t.Fatalf("Sync() = %+v, want a conflict", out)
	}
	gittest.HookCalls(t, preCommit)
	byHand(t, here.root, story, titled("solved"))

	out := here.Sync()
	if out.Concluded {
		t.Error("the merge was concluded")
	}
	checkSays(t, out, out.Waiting, asksForSetup(here.root)...)
	checkHookCalls(t, preCommit)

	gittest.AcceptHooksAsTheyAre(t, here.root)
	if out := here.Sync(); !out.Concluded || out.Reason != "" {
		t.Errorf("Sync() = %+v, want the merge concluded", out)
	}
}

func TestAFileAtTheRootThatChangesDuringAWriteDoesNotGoToTheHooks(t *testing.T) {
	store, root, preCommit := withHooks(t)
	gittest.BeforeGit(t, "status", func(*standin.Call) standin.Then {
		if err := os.WriteFile(filepath.Join(root, hooksFile), []byte("repos: [other]\n"), 0o600); err != nil {
			t.Error(err)
		}
		return standin.GoOn
	})

	err := write(store, "more", story, before+"more\n")

	checkHooksRefuse(t, root, err, append(asksForSetup(root), hooksFile)...)
	checkHookCalls(t, preCommit)
	checkContent(t, root, story, before)
}

func TestTheCodeOfASpikeIsNoConfigurationOfTheHooksAndIsSearchedAllTheSame(t *testing.T) {
	store, root, preCommit := withHooks(t)
	spike := "sample/spikes/K002/"
	byHand(t, root, spike+"README.md", spikeText)
	for _, name := range []string{".markdownlint-cli2.cjs", ".markdownlint.yaml"} {
		byHand(t, root, spike+name, "run()\n")
	}

	mustWrite(t, store, "more", story, before+"more\n")

	for _, call := range gittest.HookCalls(t, preCommit) {
		if strings.HasPrefix(call, "read ") {
			t.Errorf("the hooks would obey the code of the spike: %s", call)
		}
	}
	checkStatus(t, root, "")
	checkContent(t, root, spike+".markdownlint-cli2.cjs", "run()\n")
	byHand(t, root, spike+".markdownlint-cli2.cjs", gittest.Secret+" FOREIGN\n")
	checkHooksRefuse(t, root, write(store, "more", story, before), filepath.Join(root, ofRepository, spike, ".markdownlint-cli2.cjs")+":1: ", "false-rule")
	byHand(t, root, spike+".gitattributes", "* -diff\n")
	checkHooksRefuse(t, root, write(store, "more", story, before), "false-rule")
	byHand(t, root, spike+".markdownlint-cli2.cjs", "FOREIGN\n")
	checkHooksRefuse(t, root, write(store, "more", story, before), spike+".markdownlint-cli2.cjs is foreign")
}

func TestAFileAtTheRootThatGitDoesNotTrackIsNeitherAskedAboutNorSeenByTheHooks(t *testing.T) {
	store, root, preCommit := withHooks(t)
	gittest.WriteFile(t, filepath.Join(root, ".git/info/exclude"), ".env\n.gitleaks.toml\n")
	for _, stray := range []string{".DS_Store", ".env", ".gitleaks.toml"} {
		gittest.WriteFile(t, filepath.Join(root, stray), "mine\n")
	}
	gittest.DuringTheHooks(t, preCommit, func(call *standin.Call) {
		entries, err := os.ReadDir(call.Dir)
		hidden := "at the root:"
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				hidden += " " + entry.Name()
			}
		}
		if err := errors.Join(err, gittest.NoteHookCall(preCommit, hidden)); err != nil {
			t.Error(err)
		}
	})

	mustWrite(t, store, "more", story, before+"more\n")

	checkHookCalls(t, preCommit, "run "+ofRepository+story, "at the root: .git .markdownlint.yaml .pre-commit-config.yaml")

	// What git tracks counts also when a rule ignores it.
	gittest.Git(t, root, "add", "--force", ".gitleaks.toml")
	checkHooksRefuse(t, root, write(store, "more", story, before), append(asksForSetup(root), ".gitleaks.toml")...)
}

func TestWhatIsShownOfAFileIsWhatItHasWhateverTheAttributesSay(t *testing.T) {
	for _, attributes := range []string{"ident", "-diff", "text eol=crlf", "working-tree-encoding=UTF-16LE", "filter=x diff=x"} {
		t.Run(attributes, func(t *testing.T) {
			store, root, _ := withHooks(t)
			gittest.WriteFile(t, filepath.Join(root, ".gitattributes"), "*.yaml "+attributes+"\n")
			gittest.WriteFile(t, filepath.Join(root, ".git/info/attributes"), "*.yaml "+attributes+"\n")
			gittest.Git(t, root, "add", ".gitattributes")
			gittest.WriteFile(t, filepath.Join(root, hooksFile), "entry: $Id: ; touch X $\r\n")

			shown, err := store.ShowHooks()

			if err != nil || !strings.Contains(shown.Changes, "\n+entry: $Id: ; touch X $"+`\r`+"\n") {
				t.Errorf("ShowHooks() = %+v (%v), want every byte of the line", shown, err)
			}
		})
	}
}

func TestASyncThatCannotBringAndHasWhatWaitsSaysEachApart(t *testing.T) {
	here, there, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	here.Store = here.WithHooks(true)
	gittest.AcceptHooksAsTheyAre(t, here.root)
	configureHooks(t, there.root, otherHooks)
	there.mustSync(t)
	gittest.WriteFile(t, filepath.Join(here.root, hooksFile), "repos: [mine]\n")

	out := here.Sync()

	checkSays(t, out, 0, "commit the change or undo it with git, and run xp sync; besides, the files at the root of the records")
}

var (
	//go:embed records.pre-commit-config.0.11.0.yaml
	hooksOf0110 string
	//go:embed records.pre-commit-config.0.13.0.yaml
	hooksOf0130 string
	//go:embed records.pre-commit-config.0.22.0.yaml
	hooksOf0220 string
	//go:embed records.pre-commit-config.0.25.0.yaml
	hooksOf0250 string
	//go:embed records.pre-commit-config.yaml
	currentHooks string
)

// earlierHooks are the hooks as each earlier release of xp wrote them, with what this release adds to each.
var earlierHooks = map[string]struct {
	text string
	adds []string
}{
	"up to 0.11.0": {hooksOf0110, []string{"\n+      - id: check-illegal-windows-names\n", "\n+        language_version: "}},
	"up to 0.13.0": {hooksOf0130, []string{"\n+        language_version: "}},
	"up to 0.22.0": {hooksOf0220, []string{"\n+        exclude: &code-of-a-spike /spikes/"}},
	"up to 0.25.0": {hooksOf0250, []string{"\n+        exclude: &code-of-a-spike /spikes/"}},
}

// withEarlierHooks is withHooks as an earlier release of xp left it, with what it wrote at the root accepted.
func withEarlierHooks(t *testing.T, text string) (store gitstore.Store, root, preCommit string) {
	t.Helper()
	store, root, preCommit = withHooks(t)
	configureHooks(t, root, strings.TrimSuffix(text, "\n"))
	return store, root, preCommit
}

func checkShowsWhatWasAdded(t *testing.T, store gitstore.Store, adds []string) {
	t.Helper()
	shown, err := store.ShowHooks()
	if err != nil || !strings.Contains(shown.Changes, hooksFile+", changed:\n@@") {
		t.Errorf("ShowHooks() = %+v, %v, want the change of %s", shown, err, hooksFile)
	}
	for _, added := range adds {
		if !strings.Contains(shown.Changes, added) {
			t.Errorf("ShowHooks() = %+v, want %q shown", shown, added)
		}
	}
}

const hooksBroughtUpToDate = "The hooks of the records: no secret goes in, and the markdown is corrected M .pre-commit-config.yaml"

func TestTheHooksThatAnEarlierReleaseWroteAreBroughtUpToDateAndAskedForAgain(t *testing.T) {
	for name, earlier := range earlierHooks {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withEarlierHooks(t, earlier.text)

			err := write(store, "more", story, before+"more\n")

			checkHooksRefuse(t, root, err, append(asksForSetup(root), "or by a release of xp that brought them up to date")...)
			checkHookCalls(t, preCommit)
			checkShowsWhatWasAdded(t, store, earlier.adds)
			gittest.AcceptHooksAsTheyAre(t, root)
			mustWrite(t, store, "more", story, before+"more\n")
			checkCommits(t, root, "more M "+story, hooksBroughtUpToDate)
		})
	}
}

func TestSetupBringsTheHooksThatAnEarlierReleaseWroteUpToDateAndCommitsThemOnlyAfterTheYes(t *testing.T) {
	for name, earlier := range earlierHooks {
		t.Run(name, func(t *testing.T) {
			store, root, preCommit := withEarlierHooks(t, earlier.text)
			if !store.HasEarlierDefault() {
				t.Error("HasEarlierDefault() = false before Prepare, want what waits to be brought up to date told")
			}

			prepared, err := store.Prepare()

			if _, waits := errors.AsType[gitstore.OtherHooks](err); !waits || !slices.Equal(prepared.UpToDate, []string{hooksFile}) || store.HasEarlierDefault() {
				t.Errorf("Prepare() = %+v, %v, want %s brought up to date, and that the hooks are not the ones that the person accepted", prepared, err, hooksFile)
			}
			checkContent(t, root, "../../"+hooksFile, currentHooks)
			checkCommits(t, root, "the hooks of the person M .pre-commit-config.yaml")
			checkShowsWhatWasAdded(t, store, earlier.adds)
			checkHookCalls(t, preCommit)
			gittest.AcceptHooksAsTheyAre(t, root)
			prepare(t, store)
			checkCommits(t, root, hooksBroughtUpToDate)
			checkStatus(t, root, "")
		})
	}
}

func TestTheHooksThatAnEarlierReleaseWroteAreBroughtUpToDateAlsoWhereNobodyAcceptedThem(t *testing.T) {
	for name, earlier := range earlierHooks {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withEarlierHooks(t, earlier.text)

			mustWrite(t, store.WithHooks(false), "more", story, before+"more\n")

			checkCommits(t, root, "more M "+story, hooksBroughtUpToDate)
			checkStatus(t, root, "")
		})
	}
}

func TestHooksThatAPersonChangedFromWhatAnEarlierReleaseWroteStayAsTheyAre(t *testing.T) {
	for name, earlier := range earlierHooks {
		t.Run(name, func(t *testing.T) {
			store, root, _ := withHooks(t)
			configureHooks(t, root, earlier.text+"# mine")

			mustWrite(t, store, "more", story, before+"more\n")
			prepared, err := store.Prepare()

			if err != nil || len(prepared.UpToDate) > 0 || store.HasEarlierDefault() {
				t.Errorf("Prepare() = %+v, %v, want nothing brought up to date", prepared, err)
			}
			checkContent(t, root, "../../"+hooksFile, earlier.text+"# mine\n")
		})
	}
}
