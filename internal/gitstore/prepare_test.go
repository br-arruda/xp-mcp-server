package gitstore_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"go.yaml.in/yaml/v4"
)

const (
	hooksFile    = ".pre-commit-config.yaml"
	markdownFile = ".markdownlint.yaml"
)

func prepare(t *testing.T, store gitstore.Store, want ...string) {
	t.Helper()
	prepared, err := store.Prepare()
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if !slices.Equal(prepared.Written, want) {
		t.Errorf("Prepare() = %+v, want %v", prepared, want)
	}
}

func TestPrepareCreatesTheRepositoryWithTheThreeFilesAndDoesNothingTheSecondTime(t *testing.T) {
	root := filepath.Join(gittest.IsolateFromTheUser(t), "records")
	store := gitstore.New(root, "acme/repo", "")

	prepare(t, store, ".gitignore", hooksFile, markdownFile)
	before := gittest.Git(t, root, "log", "--format=%s", "--name-status")
	prepare(t, store)

	if after := gittest.Git(t, root, "log", "--format=%s", "--name-status"); after != before || strings.Count(after, "\nA\t") != 3 {
		t.Errorf("the history is\n%s\nwant three files, and the same as after the first time,\n%s", after, before)
	}
	checkStatus(t, root, "")
}

func TestPrepareCompletesARepositoryAndNeverTouchesWhatThePersonWrote(t *testing.T) {
	store, root := sample(t)
	gittest.WriteFile(t, filepath.Join(root, hooksFile), "repos: []\n")

	prepare(t, store, markdownFile)

	checkContent(t, root, "../../"+hooksFile, "repos: []\n")
	checkStatus(t, root, "")
	gittest.WriteFile(t, filepath.Join(root, markdownFile), "MD013: true\n")
	prepare(t, store)
	checkContent(t, root, "../../"+markdownFile, "MD013: true\n")
	checkStatus(t, root, "")
}

func TestOnlyPrepareWritesTheFilesOfTheHooksAlsoWhenTheyWereDeleted(t *testing.T) {
	for name, remove := range map[string]func(t *testing.T, root string){
		"in the folder": func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, hooksFile)); err != nil {
				t.Fatal(err)
			}
		},
		"also in the index": func(t *testing.T, root string) { gittest.Git(t, root, "rm", "--quiet", hooksFile) },
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			if _, err := os.Stat(filepath.Join(root, hooksFile)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("after a write there is %s (%v)", hooksFile, err)
			}
			prepare(t, store, hooksFile, markdownFile)
			remove(t, root)

			mustWrite(t, store, "more", story, before+"more\n")

			if _, err := os.Stat(filepath.Join(root, hooksFile)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("after a write %s is back (%v)", hooksFile, err)
			}
			checkStatus(t, root, "")
			prepare(t, store, hooksFile)
		})
	}
}

func TestTheFilesOfTheHooksThatAPersonChangedHoldWhenTheDefaultArrives(t *testing.T) {
	for name, next := range map[string]func(*testing.T, host){
		"a synchronization": func(t *testing.T, h host) { h.mustSync(t) },
		"a reading":         func(t *testing.T, h host) { h.mustExchange(t) },
		"a write":           func(t *testing.T, h host) { mustWrite(t, h.Store, "more", story, titled("more")) },
	} {
		t.Run(name, func(t *testing.T) {
			person, other, _ := twoHosts(t)
			gittest.WriteFile(t, filepath.Join(person.root, hooksFile), "repos: []\n")
			prepare(t, other.Store, hooksFile, markdownFile)
			other.mustSync(t)

			next(t, person)
			person.mustSync(t)
			other.mustSync(t)

			checkSame(t, person, other)
			checkContent(t, other.root, "../../"+hooksFile, "repos: []\n")
			prepare(t, person.Store)
		})
	}
}

func TestTheHooksThatAnEarlierReleaseWroteGiveWayToTheDefaultOfAnotherHost(t *testing.T) {
	for release, written := range earlierHooks {
		for name, earlierHere := range map[string]bool{"here": true, "there": false} {
			t.Run(release+" "+name, func(t *testing.T) {
				here, there, _ := twoHosts(t)
				earlier, current := map[bool]host{true: here, false: there}[earlierHere], map[bool]host{true: there, false: here}[earlierHere]
				gittest.WriteFile(t, filepath.Join(earlier.root, hooksFile), written.text)
				prepare(t, current.Store, hooksFile, markdownFile)
				current.mustSync(t)

				earlier.mustSync(t)
				current.mustSync(t)

				checkSame(t, here, there)
				checkContent(t, here.root, "../../"+hooksFile, currentHooks)
			})
		}
	}
}

func TestARepositoryThatWasCreatedIsToldOnceAndNotAfterPrepare(t *testing.T) {
	store, _ := sample(t)
	notices, err := store.Untold()
	if err != nil || !notices.Created {
		t.Errorf("Untold() = %+v (%v), want that the repository was created", notices, err)
	}
	if err := store.Told(notices); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, store, "more", story, before+"more\n")
	if notices, _ := store.Untold(); notices.Created {
		t.Error("it is told again")
	}

	other := gitstore.New(filepath.Join(t.TempDir(), "records"), "acme/repo", "")
	prepare(t, other, ".gitignore", hooksFile, markdownFile)
	if notices, _ := other.Untold(); notices.Created {
		t.Error("it is told after who prepared it")
	}
}

type hookWritten struct {
	ID, Files, Exclude string
	LanguageVersion    string `yaml:"language_version"`
}

type repoWritten struct {
	Rev   string
	Hooks []hookWritten
}

// reposWritten are the hooks as Prepare writes them.
func reposWritten(t *testing.T) []repoWritten {
	t.Helper()
	store, root := sample(t)
	prepare(t, store, hooksFile, markdownFile)
	content, err := os.ReadFile(filepath.Join(root, hooksFile))
	if err != nil {
		t.Fatal(err)
	}
	var hooks struct{ Repos []repoWritten }
	if err := yaml.Unmarshal(content, &hooks); err != nil {
		t.Fatal(err)
	}
	return hooks.Repos
}

// With no version pre-commit has nodeenv choose the newest Node of the list of nodejs.org wherever it does not use the
// one of the system, and with a part of a version nodeenv reads that whole list: neither can be done while the list
// has a version that is no release yet.
func TestTheHookOfTheMarkdownAsksForOneExactVersionOfNode(t *testing.T) {
	var asked []string
	for _, repo := range reposWritten(t) {
		for _, hook := range repo.Hooks {
			if hook.ID == "markdownlint-cli2" {
				asked = append(asked, hook.LanguageVersion)
			}
		}
	}
	if len(asked) != 1 || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(asked[0]) {
		t.Errorf("the hook of the markdown asks for the Node %q, want one version with its three numbers", asked)
	}
}

func TestTheHooksHaveFixedVersionsAndOnlyThoseOfMarkdownRewriteFiles(t *testing.T) {
	var seeAll, seeMarkdown []string
	for _, repo := range reposWritten(t) {
		for _, hook := range repo.Hooks {
			name := hook.ID + " " + repo.Rev
			if hook.Files == `\.md$` && strings.Contains(hook.Exclude, `K\d+/`) {
				seeMarkdown = append(seeMarkdown, name)
			} else if hook.Files+hook.Exclude == "" {
				seeAll = append(seeAll, name)
			}
		}
	}
	if want := []string{"gitleaks v8.30.1", "detect-private-key v6.0.0", "check-added-large-files v6.0.0", "check-merge-conflict v6.0.0",
		"check-illegal-windows-names v6.0.0"}; !slices.Equal(seeAll, want) {
		t.Errorf("every file is seen by %v, want %v", seeAll, want)
	}
	if want := []string{"end-of-file-fixer v6.0.0", "trailing-whitespace v6.0.0", "markdownlint-cli2 v0.20.0"}; !slices.Equal(seeMarkdown, want) {
		t.Errorf("only the markdown of the records is seen by %v, want %v", seeMarkdown, want)
	}
}

func ignoreHooksFile(t *testing.T, root string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(root, ".git/info/exclude"), hooksFile+"\n")
}

func TestTheFilesOfTheHooksThatThePersonIgnoresStayOnlyHere(t *testing.T) {
	for name, ignore := range map[string]func(t *testing.T, root string){
		"by a rule of the repository": ignoreHooksFile,
		"by the .gitignore":           func(t *testing.T, root string) { writeRules(t, root, hooksFile+"\n") },
		"by a rule for all their repositories": func(t *testing.T, root string) {
			config := filepath.Join(t.TempDir(), "config")
			// git reads a \ in a value as an escape, and takes a path of Windows with forward slashes.
			gittest.WriteFile(t, config, "[core]\nexcludesFile = "+filepath.ToSlash(config)+".ignore\n")
			gittest.WriteFile(t, config+".ignore", hooksFile+"\n")
			t.Setenv("GIT_CONFIG_GLOBAL", config)
		},
	} {
		t.Run(name, func(t *testing.T) {
			here, _, remote := twoHosts(t)
			ignore(t, here.root)
			gittest.WriteFile(t, filepath.Join(here.root, hooksFile), "mine: PRIVATE\n")

			mustWrite(t, here.Store, "more", story, titled("more"))
			here.mustSync(t)
			prepared, err := here.Prepare()
			here.mustSync(t)

			if err != nil || !slices.Equal(prepared.Written, []string{markdownFile}) || !slices.Equal(prepared.Ignored, []string{hooksFile}) {
				t.Errorf("Prepare() = %+v (%v), want only %s written and %s ignored", prepared, err, markdownFile, hooksFile)
			}
			if strings.Contains(gittest.Git(t, remote, "cat-file", "--batch-all-objects", "--batch"), "PRIVATE") {
				t.Error("the remote has what the person ignores")
			}
			checkContent(t, here.root, "../../"+hooksFile, "mine: PRIVATE\n")
		})
	}
}

func TestAFileOfTheHooksTakenOutOfGitByThePersonGoesOutAndStaysInTheFolder(t *testing.T) {
	here, there, _ := twoHosts(t)
	prepare(t, here.Store, hooksFile, markdownFile)
	here.mustSync(t)
	there.mustSync(t)
	ignoreHooksFile(t, here.root)
	gittest.Git(t, here.root, "rm", "--quiet", "--cached", hooksFile)

	here.mustSync(t)
	there.mustSync(t)

	if _, err := os.Stat(filepath.Join(here.root, hooksFile)); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(there.root, hooksFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the other host still has it (%v)", err)
	}
	checkStatus(t, here.root, "")
}

func TestAReadingWritesNoRulesBecauseOfAFileThatThePersonIgnores(t *testing.T) {
	here, _, _ := twoHosts(t)
	withoutRules(t, here.root)
	ignoreHooksFile(t, here.root)
	gittest.WriteFile(t, filepath.Join(here.root, hooksFile), "mine\n")

	here.mustExchange(t)

	checkCommits(t, here.root, "by a person D .gitignore")
}

func TestAFileThatThePersonIgnoresIsNotLostWhenAnotherHostSendsOne(t *testing.T) {
	here, there, _ := twoHosts(t)
	ignoreHooksFile(t, here.root)
	gittest.WriteFile(t, filepath.Join(here.root, hooksFile), "mine\n")
	prepare(t, there.Store, hooksFile, markdownFile)
	there.mustSync(t)

	out := here.Sync()

	checkSays(t, out, 0, hooksFile)
	checkContent(t, here.root, "../../"+hooksFile, "mine\n")
}
