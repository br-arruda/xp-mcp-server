package gitstore_test

import (
	"errors"
	"os"
	"path/filepath"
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
	written, err := store.Prepare()
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if !slices.Equal(written, want) {
		t.Errorf("Prepare() = %v, want %v", written, want)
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

func TestTheHooksHaveFixedVersionsAndOnlyThoseOfMarkdownRewriteFiles(t *testing.T) {
	store, root := sample(t)
	prepare(t, store, hooksFile, markdownFile)
	content, err := os.ReadFile(filepath.Join(root, hooksFile))
	if err != nil {
		t.Fatal(err)
	}
	var hooks struct {
		Repos []struct {
			Rev   string
			Hooks []struct{ ID, Files, Exclude string }
		}
	}
	if err := yaml.Unmarshal(content, &hooks); err != nil {
		t.Fatal(err)
	}
	var seeAll, seeMarkdown []string
	for _, repo := range hooks.Repos {
		for _, hook := range repo.Hooks {
			name := hook.ID + " " + repo.Rev
			if hook.Files == `\.md$` && strings.Contains(hook.Exclude, `K\d+/`) {
				seeMarkdown = append(seeMarkdown, name)
			} else if hook.Files+hook.Exclude == "" {
				seeAll = append(seeAll, name)
			}
		}
	}
	if want := []string{"gitleaks v8.30.1", "detect-private-key v6.0.0", "check-added-large-files v6.0.0", "check-merge-conflict v6.0.0"}; !slices.Equal(seeAll, want) {
		t.Errorf("every file is seen by %v, want %v", seeAll, want)
	}
	if want := []string{"end-of-file-fixer v6.0.0", "trailing-whitespace v6.0.0", "markdownlint-cli2 v0.20.0"}; !slices.Equal(seeMarkdown, want) {
		t.Errorf("only the markdown of the records is seen by %v, want %v", seeMarkdown, want)
	}
}
