package workflow_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const wholeCI = "needs.full.outputs.all == 'true'"

func TestAPullRequestStartsNoPartOfWindowsOrMacOSByItself(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	full := jobs["full"]
	if got, want := full.Outputs["all"], "${{ github.event_name == 'push' || github.run_attempt > 1 }}"; got != want {
		t.Errorf("everything runs when %q, want %q", got, want)
	}
	if full.Needs != nil {
		t.Errorf("full waits for %v: to run that job again would start everything", full.Needs)
	}
	if full.Name != "" {
		t.Errorf("full is named %q, and full-ci.yml looks for it by its key", full.Name)
	}
	for _, name := range []string{"windows-parts", "macos-parts"} {
		job := jobs[name]
		if got := fmt.Sprint(job.Needs); got != "[full]" || job.If != wholeCI {
			t.Errorf("%s waits for %s and runs when %q", name, got, job.If)
		}
	}
}

// GitHub takes a job that was skipped for one that passed, by its name.
func TestOnlyTheWholeCIReportsTheNamesThatMasterRequires(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	for name, test := range map[string]struct{ required, condition, needs string }{
		"windows":   {"Windows", "${{ always() && " + wholeCI + " }}", "[full check windows-parts]"},
		"macos":     {"macOS", "${{ always() && " + wholeCI + " }}", "[full check macos-parts]"},
		"sonarqube": {"SonarQube", "${{ always() }}", "[full check windows macos]"},
	} {
		job := jobs[name]
		named := regexp.MustCompile(`^\$\{\{ ` + regexp.QuoteMeta(wholeCI) + ` && '(.+)' \|\| '(.+)' \}\}$`).FindStringSubmatch(job.Name)
		if named == nil || named[1] != test.required || named[2] == test.required {
			t.Errorf("%s is named %q", name, job.Name)
		}
		if job.If != test.condition {
			t.Errorf("%s runs when %q, want %q", name, job.If, test.condition)
		}
		if got := fmt.Sprint(job.Needs); got != test.needs {
			t.Errorf("%s waits for %s, want %s", name, got, test.needs)
		}
	}
	for name, job := range jobs {
		if job.Name == "Windows" || job.Name == "macOS" || job.Name == "SonarQube" {
			t.Errorf("%s reports %q in every run", name, job.Name)
		}
	}
}

func TestTheAnalysisWithLinuxAlonePassesOverTheCodeThatLinuxDoesNotCompile(t *testing.T) {
	var args string
	for _, step := range read(t, "ci.yml").Jobs["sonarqube"].Steps {
		if step.Name == "SonarQube Scan" {
			args = fmt.Sprint(step.With["args"])
		}
	}
	found := regexp.MustCompile(`\$\{\{ needs\.full\.outputs\.all != 'true' && '-Dsonar\.coverage\.exclusions=\*\*/(\S+) `).FindStringSubmatch(args)
	if found == nil {
		t.Fatalf("no exclusion for the coverage of Linux alone in %q", args)
	}
	command := exec.Command("go", "list", "-f", `{{range .IgnoredGoFiles}}{{.}}{{"\n"}}{{end}}`, "../../...")
	command.Env = append(os.Environ(), "GOOS=linux")
	said, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	files := 0
	for _, file := range strings.Fields(string(said)) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		files++
		if matched, err := path.Match(found[1], file); err != nil || !matched {
			t.Errorf("%s is not compiled on Linux, and %s does not take it out of the coverage", file, found[1])
		}
	}
	if files == 0 {
		t.Error("go names no file that Linux does not compile")
	}
}

func TestTheWorkflowOfTheCommentHasOnlyThePermissionsThatItNeeds(t *testing.T) {
	workflow := read(t, "full-ci.yml")
	if len(workflow.Permissions) != 0 || len(workflow.Jobs) != 1 {
		t.Errorf("the workflow has the permissions %v and %d jobs", workflow.Permissions, len(workflow.Jobs))
	}
	job := workflow.Jobs["ask"]
	if got, want := fmt.Sprint(job.Permissions), "map[actions:write contents:read pull-requests:write]"; got != want {
		t.Errorf("the job has %s, want %s", got, want)
	}
	for _, step := range job.Steps {
		if strings.Contains(step.Run, "${{") {
			t.Errorf("the step %q has an expression in its script", step.Name)
		}
		if step.With["ref"] != nil || step.With["repository"] != nil {
			t.Errorf("%s takes other code than the one of master: %v", step.Uses, step.With)
		}
	}
}

// It stands for gh, and answers what `answers.json` has for the path, the last answer again when there are no more.
const github = `
def --wrapped gh [...args] {
  let path = $args | where $it starts-with 'repos/' | first
  let before = if ('asked.txt' | path exists) { open --raw asked.txt | lines | where $it == $"gh ($path)" | length } else { 0 }
  $"gh ($path)\n" | save --append asked.txt
  if ($path ends-with '/comments') {
    $args | last | str replace 'body=' '' | save --append said.txt
    return
  }
  let answers = open answers.json | get --optional ([$path] | into cell-path)
  if $answers == null { ^nu -c 'exit 1' }
  $answers | get ([$before (($answers | length) - 1)] | math min) | to json
}
def sleep [_: duration] { "sleep\n" | save --append asked.txt }
`

func TestTheWholeCIIsAskedForInAComment(t *testing.T) {
	const repository = "repos/example/sample/"
	const rerun = "gh " + repository + "actions/jobs/7/rerun"
	type answers map[string][]any
	runs := func(status, conclusion string) any {
		return map[string]any{"workflow_runs": []any{map[string]any{
			"id": 5, "status": status, "conclusion": conclusion, "html_url": "https://example.com/runs/5",
		}}}
	}
	with := func(of ...any) answers {
		return answers{
			repository + "pulls/3": {map[string]any{"head": map[string]any{"sha": "abc"}}},
			repository + "actions/workflows/ci.yml/runs?event=pull_request&head_sha=abc&per_page=1": of,
			repository + "actions/runs/5/jobs?per_page=100": {map[string]any{"jobs": []any{
				map[string]any{"id": 6, "name": "check"}, map[string]any{"id": 7, "name": "full"},
			}}},
			repository + "actions/jobs/7/rerun": {map[string]any{}},
		}
	}
	refused := with(runs("completed", "success"))
	delete(refused, repository+"actions/jobs/7/rerun")
	ended := with(runs("completed", "failure"))

	for name, test := range map[string]struct {
		comment, author string
		answers         answers
		fails, starts   bool
		sleeps          int
		says            string
	}{
		"a code owner":                      {"run full CI", "Owner", ended, false, true, 0, "https://example.com/runs/5"},
		"blanks around, the second owner":   {" \r\n run full CI\r\n", "second", ended, false, true, 0, "abc"},
		"the run did not end yet":           {"run full CI", "owner", with(runs("queued", ""), runs("in_progress", ""), runs("completed", "success")), false, true, 2, "https://example.com/runs/5"},
		"who is no code owner":              {"run full CI", "somebody", ended, false, false, 0, "Only a code owner"},
		"who has a part of an owner's name": {"run full CI", "own", ended, false, false, 0, "Only a code owner"},
		"who is only in a comment of it":    {"run full CI", "former", ended, false, false, 0, "Only a code owner"},
		"a comment that says more":          {"please run full CI", "owner", ended, false, false, 0, ""},
		"no run":                            {"run full CI", "owner", with(map[string]any{"workflow_runs": []any{}}), true, false, 0, "no run"},
		"a run that waits for approval":     {"run full CI", "owner", with(runs("completed", "action_required")), true, false, 0, "approv"},
		"a run that never ends":             {"run full CI", "owner", with(runs("in_progress", "")), true, false, 120, "did not end"},
		"GitHub refuses to run it again":    {"run full CI", "owner", refused, true, true, 0, "did not start"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			write(t, filepath.Join(folder, ".github", "CODEOWNERS"), "# @former\n* @oWner # @former\n\n/docs/ docs@example.com @second\n")
			content, err := json.Marshal(test.answers)
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(folder, "answers.json"), string(content))
			step := script(t, read(t, "full-ci.yml"), "ask", "What the comment asks for")
			said, err := runScript(t, folder, github+step,
				"COMMENT="+test.comment, "AUTHOR="+test.author, "PULL_REQUEST=3", "GITHUB_REPOSITORY=example/sample",
				"GITHUB_SERVER_URL=https://example.com", "GITHUB_RUN_ID=9")
			if (err != nil) != test.fails {
				t.Errorf("the step ended with %v:\n%s", err, said)
			}
			asked, _ := os.ReadFile(filepath.Join(folder, "asked.txt"))
			if got := strings.Contains(string(asked), rerun+"\n"); got != test.starts {
				t.Errorf("it asked GitHub:\n%s", asked)
			}
			if got := strings.Count(string(asked), "sleep\n"); got != test.sleeps {
				t.Errorf("it waited %d times, want %d", got, test.sleeps)
			}
			answer, err := os.ReadFile(filepath.Join(folder, "said.txt"))
			if test.says == "" {
				if err == nil {
					t.Errorf("it answered %q", answer)
				}
				return
			}
			contains(t, string(answer), test.says)
		})
	}
}
