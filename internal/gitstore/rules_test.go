package gitstore_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gitstore"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const rulesCommit = "The .gitignore of the records: secrets and generated files stay out A .gitignore"

func rulesIn(t *testing.T, root string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func writeRules(t *testing.T, root, content string) {
	t.Helper()
	gittest.WriteFile(t, filepath.Join(root, ".gitignore"), content)
}

func commitByPerson(t *testing.T, root string, paths ...string) {
	t.Helper()
	gittest.Git(t, root, append([]string{"add", "--all", "--"}, paths...)...)
	gittest.Git(t, root, append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "by a person", "--"}, paths...)...)
}

// withoutRules leaves the repository as a version of xp that did not write them.
func withoutRules(t *testing.T, root string) {
	t.Helper()
	if err := os.Remove(filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	commitByPerson(t, root, ".gitignore")
}

func TestTheFirstCommitHasWhatGitIgnoresByDefault(t *testing.T) {
	_, root := sample(t)

	all := commits(t, root)
	if first := all[len(all)-1]; first != rulesCommit {
		t.Errorf("the first commit is %q, want %q", first, rulesCommit)
	}
	head := strings.Join(strings.SplitN(rulesIn(t, root), "\n", 3)[:2], "\n")
	for _, says := range []string{"xp", "change", "empty"} {
		if !strings.Contains(head, says) {
			t.Errorf("the file starts with\n%s\nwant it to say %q", head, says)
		}
	}
	checkStatus(t, root, "")
}

func TestSecretsAndWhatIsGeneratedBesideASpikeStayOutByDefault(t *testing.T) {
	left := []string{
		".env", ".env.local", ".envrc", "lib/.env", "server.pem", "server.key", "server.p12", "server.pfx", "server.jks", "server.crt", "server.cer", "id_rsa", "id_ed25519",
		"credentials.json", "client_secret_1.json", "service-account.json", ".aws/credentials", ".git-credentials", ".netrc", ".npmrc", ".pypirc",
		"terraform.tfstate", "terraform.tfstate.backup", "prod.tfvars", ".terraform/modules/a.tf", "kubeconfig", "kubeconfig.yaml", "lab.kubeconfig", ".kube/config",
		"node_modules/a/index.js", ".venv/a.py", "__pycache__/a.pyc", ".gradle/a", ".cache/a",
	}
	taken := []string{
		".env.example", ".terraform.lock.hcl", "bin/a", "build/a", "credentials/a.go", "dist/a", "id_rsa.pub", "kubeconfig.go", "lib/a", "main.tf", "out/a",
		"package.json", "target/a", "vendor/a",
	}
	store, root := twoIterationsWithASpike(t)
	for _, name := range slices.Concat(left, taken) {
		byHand(t, root, spikeFolder+"/"+name, "x")
	}

	mustWrite(t, store, "more", story, before+"more\n")

	want := append(slices.Clone(taken), "README.md", "old/main.go")
	slices.Sort(want)
	if held := heldIn(t, root, spikeFolder); !slices.Equal(held, want) {
		t.Errorf("git has\n%v\nwant\n%v", held, want)
	}
}

func TestNoRecordIsLeftOutByTheDefaultAlsoWhenItsRepositoryAndProjectAreNamedAsASecret(t *testing.T) {
	root := filepath.Join(gittest.IsolateFromTheUser(t), "records")
	files := []string{"project.md", "it01/iteration.md", "it01/S001.md", "it01/K002/README.md"}
	for _, name := range []string{"kubeconfig", "credentials", "env", "cache", "npmrc"} {
		store := gitstore.New(root, name+"/"+name, "")
		for file, content := range map[string]string{
			files[0]: "---\n---\n", files[1]: "---\ntitle: a\nstatus: open\n---\n", files[2]: before, files[3]: spikeText, "it01/K002/main.go": "x",
		} {
			gittest.WriteFile(t, store.Path(name, file), content)
		}
		if err := store.Write(name, func(fs.FS) (gitstore.Change, error) { return gitstore.Change{}, nil }, noAnswer); err != nil {
			t.Fatal(err)
		}
	}

	checkStatus(t, root, "")
	if ignored := gittest.Git(t, root, "ls-files", "--others"); ignored != "" {
		t.Errorf("git does not have\n%s", ignored)
	}
}

func TestARepositoryWithNoRulesGetsThemInACommitOfTheirOwnBeforeWhatWasChangedByHand(t *testing.T) {
	store, root := twoIterationsWithASpike(t)
	byHand(t, root, spikeFolder+"/held.key", "held")
	withoutRules(t, root)
	gittest.Git(t, root, "add", "--force", "acme/repo/"+spikeFolder+"/held.key")
	commitByPerson(t, root, "acme/repo/"+spikeFolder+"/held.key")
	byHand(t, root, spikeFolder+"/.env", "SECRET")
	byHand(t, root, spikeFolder+"/probe.py", "x")
	byHand(t, root, "mine.txt", "mine")
	gittest.Git(t, root, "add", "acme/repo/mine.txt")

	mustWrite(t, store, "more", story, before+"more\n")
	mustWrite(t, store, "more", story, before)

	checkCommits(t, root, "more M "+story, "more M "+story, "sample it01: K002 changed by hand A "+spikeFolder+"/probe.py", rulesCommit, "by a person A "+spikeFolder+"/held.key")
	checkNotCommitted(t, root, "SECRET")
	checkStatus(t, root, "A  acme/repo/mine.txt\n")
	if held := heldIn(t, root, spikeFolder); !slices.Contains(held, "held.key") {
		t.Errorf("git has %v, want also what it had", held)
	}
}

func TestTheRulesOfThePersonAreNeverTouched(t *testing.T) {
	for _, rules := range []string{"", "*.mine\n"} {
		for _, committed := range []bool{true, false} {
			store, root := sample(t)
			if committed {
				writeRules(t, root, rules)
				commitByPerson(t, root, ".gitignore")
			} else {
				withoutRules(t, root)
				writeRules(t, root, rules)
			}
			was := gittest.Git(t, root, "status", "--porcelain")

			mustWrite(t, store, "more", story, before+"more\n")

			checkCommits(t, root, "more M "+story, "by a person "+map[bool]string{true: "M", false: "D"}[committed]+" .gitignore")
			if now := rulesIn(t, root); now != rules {
				t.Errorf("the rules are %q, want them as they were, %q", now, rules)
			}
			checkStatus(t, root, was)
		}
	}
}

func TestALinkInThePlaceOfTheRulesIsOfThePerson(t *testing.T) {
	store, root := sample(t)
	withoutRules(t, root)
	if err := os.Symlink("nowhere", filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, store, "more", story, before+"more\n")

	checkCommits(t, root, "more M "+story, "by a person D .gitignore")
	if target, err := os.Readlink(filepath.Join(root, ".gitignore")); target != "nowhere" {
		t.Errorf("the link goes to %q (%v), want it as it was", target, err)
	}
}

func TestRulesThatWereDeletedComeBack(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, root string){
		"only in the folder": func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, ".gitignore")); err != nil {
				t.Fatal(err)
			}
		},
		"in the folder and the index": func(t *testing.T, root string) { gittest.Git(t, root, "rm", "--quiet", ".gitignore") },
		"only in the index":           func(t *testing.T, root string) { gittest.Git(t, root, "rm", "--quiet", "--cached", ".gitignore") },
	} {
		t.Run(name, func(t *testing.T) {
			store, root := sample(t)
			rules := rulesIn(t, root)
			prepare(t, root)

			mustWrite(t, store, "more", story, before+"more\n")

			if now := rulesIn(t, root); now != rules {
				t.Errorf("the rules are %q, want the default", now)
			}
			checkCommits(t, root, "more M "+story, "create story A "+story)
			checkStatus(t, root, "")
		})
	}
}

func TestRulesThatAKilledCommandDidNotCommitAreCommittedByTheNext(t *testing.T) {
	store, root := sample(t)
	rules := rulesIn(t, root)
	withoutRules(t, root)
	writeRules(t, root, rules)

	mustWrite(t, store, "more", story, before+"more\n")

	checkCommits(t, root, "more M "+story, rulesCommit)
	checkStatus(t, root, "")
}

func TestAReadingDoesNotWriteTheRules(t *testing.T) {
	here, _, _ := twoHosts(t)
	withoutRules(t, here.root)

	here.mustExchange(t)

	checkCommits(t, here.root, "by a person D .gitignore")
	checkStatus(t, here.root, "")
}

func TestWhatWasChangedByHandIsCommittedByASynchronizationOnlyAfterTheRules(t *testing.T) {
	here, there, _ := twoHosts(t)
	mustWrite(t, here.Store, "create spike", spikeFile, spikeText)
	withoutRules(t, here.root)
	byHand(t, here.root, "sample/it01/K003/.env", "SECRET")
	byHand(t, here.root, "sample/it01/K003/probe.py", "x")

	here.mustSync(t)
	there.mustSync(t)

	checkNotCommitted(t, there.root, "SECRET")
	checkSame(t, here, there)
	checkCommits(t, there.root, "sample it01: K003 changed by hand A sample/it01/K003/probe.py", rulesCommit)
}

func TestAHostUsesTheRulesThatTheRemoteAlreadyHas(t *testing.T) {
	here, _, remote := twoHosts(t)
	writeRules(t, here.root, "*.mine\n")
	commitByPerson(t, here.root, ".gitignore")
	here.mustExchange(t)
	third := newHost(t, remote)
	third.mustExchange(t)

	mustWrite(t, third.Store, "more", story, before+"more\n")

	checkCommits(t, third.root, "more M "+story, "by a person M .gitignore")
	if now := rulesIn(t, third.root); now != "*.mine\n" {
		t.Errorf("the rules are %q, want the ones of the remote", now)
	}
}

func TestTwoHostsThatGetTheRulesAtTheSameTimeJoinAndTheOnesOfAPersonStay(t *testing.T) {
	for name, rules := range map[string]string{"default": "", "of a person": "*.mine\n"} {
		for _, ofThePersonHere := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				here, there, _ := twoHosts(t)
				withoutRules(t, here.root)
				here.mustExchange(t)
				there.mustExchange(t)
				person, other := here, there
				if !ofThePersonHere {
					person, other = there, here
				}
				if rules != "" {
					writeRules(t, person.root, rules)
					commitByPerson(t, person.root, ".gitignore")
				}
				mustWrite(t, person.Store, "more", story, titled("more"))
				mustWrite(t, other.Store, "more", "sample/it01/S002.md", titled("more"))

				here.mustExchange(t)
				there.mustExchange(t)
				here.mustExchange(t)

				checkSame(t, here, there)
				if now := rulesIn(t, here.root); rules != "" && now != rules || now == "" {
					t.Errorf("the rules are %q, want the ones of the person, or the default when there are none", now)
				}
			})
		}
	}
}

func TestTwoHostsThatStartedWithNoNetworkJoinWithOneFileOfRules(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	remote := newRemote(t)
	here, there := newHost(t, remote), newHost(t, remote)
	mustWrite(t, here.Store, "create project", "sample/project.md", "---\n---\n")
	mustWrite(t, there.Store, "create project", "another/project.md", "---\n---\n")

	here.mustExchange(t)
	there.mustExchange(t)
	here.mustSync(t)

	checkSame(t, here, there)
	if _, err := os.Stat(filepath.Join(here.root, ".gitignore")); errors.Is(err, os.ErrNotExist) {
		t.Error("the rules are gone")
	}
}
