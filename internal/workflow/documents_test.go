package workflow_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestAChangeIsOfDocumentsAloneOnlyWhenEveryFileOfItIsOne(t *testing.T) {
	workflow := read(t, "ci.yml")
	step := script(t, workflow, "changes", "Whether every file is a document")
	for name, test := range map[string]struct {
		changed []string
		want    string
	}{
		"the documents":                 {[]string{"docs/project.md", "docs/design/a picture.svg", "docs/a.png", "docs/a.jpg", "docs/a.gif", "docs/ação.md"}, "true"},
		"the markdown at the root":      {[]string{"README.md"}, "true"},
		"the markdown of GitHub":        {[]string{".github/pull_request_template.md", ".github/ISSUE_TEMPLATE/idea.md"}, "true"},
		"a document and code":           {[]string{"docs/project.md", "main.go"}, "false"},
		"code among the documents":      {[]string{"docs/project.md", "docs/sample.go"}, "false"},
		"the skill":                     {[]string{"skills/xp/SKILL.md"}, "false"},
		"a script":                      {[]string{"scripts/fuzz.nu"}, "false"},
		"the data of a test":            {[]string{"internal/workflow/testdata/what-changes-43.md"}, "false"},
		"a workflow":                    {[]string{".github/workflows/ci.yml"}, "false"},
		"a file of the root":            {[]string{"mise.toml"}, "false"},
		"a folder with a like name":     {[]string{"internal/docs/a.go", "docs.go"}, "false"},
		"no file":                       {nil, "false"},
		"code that became a document":   {[]string{"docs/moved.md", "-moved.go"}, "false"},
		"a document that was taken out": {[]string{"-docs/old.md"}, "true"},
	} {
		for _, event := range []string{"pull_request", "push"} {
			t.Run(name+", in a "+event, func(t *testing.T) {
				gittest.IsolateFromTheUser(t)
				folder := gittest.NewCheckout(t, "https://example.com/acme/shop.git")
				commit := func(message string) string {
					gittest.Git(t, folder, "add", "--all")
					gittest.Git(t, folder, "-c", "user.name=somebody", "-c", "user.email=somebody@example.com", "commit", "--quiet", "--allow-empty", "--message", message)
					return strings.TrimSpace(gittest.Git(t, folder, "rev-parse", "HEAD"))
				}
				write(t, filepath.Join(folder, "moved.go"), "package shop\n")
				write(t, filepath.Join(folder, "docs", "old.md"), "# Old\n")
				before := commit("before")
				gittest.Git(t, folder, "checkout", "--quiet", "-b", "feature-a")
				for _, file := range test.changed {
					if gone, isGone := strings.CutPrefix(file, "-"); isGone {
						if err := os.Remove(filepath.Join(folder, filepath.FromSlash(gone))); err != nil {
							t.Fatal(err)
						}
						continue
					}
					write(t, filepath.Join(folder, filepath.FromSlash(file)), "package shop\n")
					// Two commits, as only the last one would hide the first.
					commit(file)
				}
				commit("the last of the branch")
				gittest.Git(t, folder, "checkout", "--quiet", "-")
				if event == "pull_request" {
					// What entered `master` meanwhile is no part of the change.
					write(t, filepath.Join(folder, "other.go"), "package shop\n")
					commit("other")
					before = "HEAD^1"
				}
				gittest.Git(t, folder, "-c", "user.name=somebody", "-c", "user.email=somebody@example.com", "merge", "--quiet", "--no-ff", "--message", "merge", "feature-a")

				answer := filepath.Join(t.TempDir(), "output")
				said, err := runScript(t, folder, step, "BEFORE="+before, "GITHUB_OUTPUT="+answer)
				if err != nil {
					t.Fatalf("%v:\n%s", err, said)
				}
				got, err := os.ReadFile(answer)
				if want := "documents=" + test.want + "\n"; err != nil || string(got) != want {
					t.Errorf("it answers %q, want %q (%v)", got, want, err)
				}
			})
		}
	}
	for _, step := range workflow.Jobs["changes"].Steps {
		if got, want := step.Env["BEFORE"], "${{ github.event_name == 'push' && github.event.before || 'HEAD^1' }}"; step.Run != "" && got != want {
			t.Errorf("the change is compared with %q, want %q", got, want)
		}
	}
}

func TestAChangeOfDocumentsAloneBuildsAndTestsNothingAndGivesTheAnswersThatMasterRequires(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	required := []string{"SonarQube", "Windows", "check", "macOS"}
	linux := []string{"changes", "check", "full", "sonarqube"}
	systems := append([]string{"macos", "macos-parts", "windows", "windows-parts"}, linux...)
	for name, test := range map[string]struct {
		event, documents, all string
		runs, answers         []string
	}{
		"documents":                       {"pull_request", "true", "false", []string{"answers", "changes", "documents", "full"}, required},
		"documents, with everything":      {"pull_request", "true", "true", []string{"answers", "changes", "documents", "full"}, required},
		"documents, on master":            {"push", "true", "true", []string{"changes", "documents", "full"}, nil},
		"documents that failed":           {"pull_request", "true", "false", []string{"answers", "changes", "documents", "full"}, required},
		"files that nobody could list":    {"pull_request", "", "false", linux, []string{"check"}},
		"something else":                  {"pull_request", "false", "false", linux, []string{"check"}},
		"something else, with everything": {"pull_request", "false", "true", append([]string{"fuzz"}, systems...), required},
		"something else, on master":       {"push", "false", "true", append([]string{"build", "release"}, systems...), required},
	} {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{
				"always()": "true", "github.event_name": test.event, "needs.changes.outputs.documents": test.documents,
				"needs.full.outputs.all": test.all, "needs.build.outputs.tags": "v1.0.0",
			}
			runs := map[string]bool{}
			var starts func(string) bool
			starts = func(job string) bool {
				if _, known := runs[job]; !known {
					// GitHub skips a job when one that it waits for, also through another, was skipped or failed, unless it always runs.
					waits := strings.Contains(jobs[job].If, "always()") || !slices.ContainsFunc(namesOf(jobs[job].Needs), func(of string) bool {
						return !starts(of) || of == "documents" && name == "documents that failed"
					})
					runs[job] = waits && (jobs[job].If == "" || evaluate(t, jobs[job].If, values) == "true")
				}
				return runs[job]
			}
			var ran, answers []string
			for job, about := range jobs {
				if starts(job) {
					ran = append(ran, job)
				}
				named := []string{about.Name}
				if about.Name == "" {
					named = []string{job}
				} else if matrix, _ := about.Strategy.Matrix["answer"].([]any); matrix != nil {
					named = nil
					for _, answer := range matrix {
						values["matrix.answer"] = answer.(string)
						named = append(named, evaluate(t, about.Name, values))
					}
				} else if about.Strategy.Matrix == nil {
					named[0] = evaluate(t, about.Name, values)
				}
				for _, answer := range named {
					// A job that was skipped answers too, and GitHub takes its answer for a yes.
					if slices.Contains(required, answer) && (starts(job) || test.event == "pull_request") {
						answers = append(answers, answer)
					}
				}
			}
			slices.Sort(ran)
			slices.Sort(answers)
			if want := slices.Sorted(slices.Values(test.runs)); !slices.Equal(ran, want) {
				t.Errorf("the jobs %q run, want %q", ran, want)
			}
			if !slices.Equal(answers, test.answers) {
				t.Errorf("the answers are %q, want %q", answers, test.answers)
			}
		})
	}
}

func TestTheFilesAreListedOnlyAgainstMasterAndAListThatFailedLeavesEverythingToRun(t *testing.T) {
	steps := read(t, "ci.yml").Jobs["changes"].Steps
	for _, step := range steps {
		if !step.ContinueOnError {
			t.Errorf("the job ends with the step %q%s, and check is skipped", step.Name, step.Uses)
		}
	}
	last := steps[len(steps)-1]
	for of, want := range map[[2]string]string{{"push", ""}: "true", {"pull_request", "master"}: "true", {"pull_request", "feature-a"}: "false"} {
		if last.If == "" {
			t.Fatal("the files are listed whatever the base")
		}
		if got := evaluate(t, last.If, map[string]string{"github.event_name": of[0], "github.base_ref": of[1]}); got != want {
			t.Errorf("in a %s to %q the files are listed: %s, want %s", of[0], of[1], got, want)
		}
	}
}

// It knows only the operators that the conditions and the names of the jobs have.
func evaluate(t *testing.T, expression string, values map[string]string) string {
	t.Helper()
	expression = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(expression, "${{"), "}}"))
	value := func(of string) string {
		of = strings.TrimSpace(of)
		if literal := regexp.MustCompile(`^'([^']*)'$`).FindStringSubmatch(of); literal != nil {
			return literal[1]
		}
		known, found := values[of]
		if !found {
			t.Fatalf("%q in %q is none of %q", of, expression, slices.Sorted(maps.Keys(values)))
		}
		return known
	}
	var last string
	for either := range strings.SplitSeq(expression, "||") {
		for both := range strings.SplitSeq(either, "&&") {
			if left, right, found := strings.Cut(both, "=="); found {
				last = fmt.Sprint(value(left) == value(right))
			} else if left, right, found := strings.Cut(both, "!="); found {
				last = fmt.Sprint(value(left) != value(right))
			} else {
				last = value(both)
			}
			if last == "false" {
				break
			}
		}
		if last != "false" {
			break
		}
	}
	return last
}

func TestTheAnswersForDocumentsAloneAreANoWhenTheirChecksDidNotPass(t *testing.T) {
	answers := read(t, "ci.yml").Jobs["answers"]
	if got := fmt.Sprint(answers.Needs); got != "[changes documents]" {
		t.Errorf("the answers wait for %s", got)
	}
	if len(answers.Steps) != 1 || answers.Steps[0].Run != "exit 1" || answers.Steps[0].If != "${{ always() && needs.documents.result != 'success' }}" {
		t.Errorf("the answers come from %+v", answers.Steps)
	}
}

func TestADocumentHasTheChecksOfBeforeACommitWithWhateverItComes(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	const markdown, secrets, inAPullRequest = "pre-commit run rumdl-check --all-files", "go run $\"github.com/zricethezav/gitleaks/v8@", "github.event_name == 'pull_request'"
	run := map[string]string{}
	for _, job := range []string{"check", "documents"} {
		for _, step := range jobs[job].Steps {
			run[job] += step.Run + "\n"
			// On `master` it would keep a cache with nothing of the tests, by the key of the one of check.
			if job == "documents" && strings.Contains(step.Uses, "setup-go") && step.If != inAPullRequest {
				t.Errorf("documents installs Go when %q", step.If)
			}
			if strings.Contains(step.Run, secrets) && step.If != inAPullRequest {
				t.Errorf("%s looks for secrets when %q", job, step.If)
			}
		}
		if job == "check" && fmt.Sprint(jobs[job].Steps[0].With["fetch-depth"]) != "0" {
			t.Errorf("%s has not the commits of the pull request", job)
		}
		contains(t, run[job], markdown, secrets)
	}
	if got, want := jobs["documents"].Steps[0].With["fetch-depth"], "${{ github.event_name == 'pull_request' && '0' || '1' }}"; got != want {
		t.Errorf("documents takes %v commits, want %s", got, want)
	}
	contains(t, run["documents"], "xp check decisions ...(glob docs/decisions/ADR-*.md)")
	if strings.Contains(run["check"], "check decisions") {
		t.Error("check looks at the form of the decisions twice: a test of Go does it too")
	}
	if regexp.MustCompile(`\bgo (run|build|test|install)\b|mise run`).MatchString(strings.ReplaceAll(run["documents"], secrets, "")) {
		t.Errorf("documents builds the program:\n%s", run["documents"])
	}
}
