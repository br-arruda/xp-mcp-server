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

const wholeCI = "needs.full.outputs.all == 'true' && needs.changes.outputs.documents != 'true'"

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
		if got := fmt.Sprint(job.Needs); got != "[changes full]" || job.If != wholeCI {
			t.Errorf("%s waits for %s and runs when %q", name, got, job.If)
		}
	}
}

// GitHub takes a job that was skipped for one that passed, by its name.
func TestOnlyTheWholeCIReportsTheNamesThatMasterRequires(t *testing.T) {
	jobs := read(t, "ci.yml").Jobs
	for name, test := range map[string]struct{ required, condition, needs string }{
		"windows":   {"Windows", "${{ always() && " + wholeCI + " }}", "[changes full check windows-parts]"},
		"macos":     {"macOS", "${{ always() && " + wholeCI + " }}", "[changes full check macos-parts]"},
		"sonarqube": {"SonarQube", "${{ always() && needs.changes.outputs.documents != 'true' }}", "[changes full check windows macos]"},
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

func TestTheAnalysisFailsWithoutWhatItWaitsFor(t *testing.T) {
	var condition string
	for _, step := range read(t, "ci.yml").Jobs["sonarqube"].Steps {
		if step.Name == "Fail when a job that it waits for did not pass" {
			condition = strings.TrimSuffix(strings.TrimPrefix(step.If, "${{"), "}}")
		}
	}
	for name, test := range map[string]struct {
		full, all, check, windows, macos string
		fails                            bool
	}{
		"Linux alone passed":              {"success", "false", "success", "skipped", "skipped", false},
		"Linux alone, and check failed":   {"success", "false", "failure", "skipped", "skipped", true},
		"full failed":                     {"failure", "", "success", "skipped", "skipped", true},
		"everything passed":               {"success", "true", "success", "success", "success", false},
		"everything, and check failed":    {"success", "true", "failure", "success", "success", true},
		"everything, and Windows failed":  {"success", "true", "success", "failure", "success", true},
		"everything, and macOS cancelled": {"success", "true", "success", "success", "cancelled", true},
	} {
		t.Run(name, func(t *testing.T) {
			// Nushell compares and groups as GitHub does, with other words for the operators.
			said, err := runScript(t, t.TempDir(), "print ("+strings.NewReplacer(
				"\n", " ", "always()", "true", "&&", "and", "||", "or",
				"needs.full.outputs.all", "'"+test.all+"'",
				"needs.full.result", "'"+test.full+"'",
				"needs.check.result", "'"+test.check+"'",
				"needs.windows.result", "'"+test.windows+"'",
				"needs.macos.result", "'"+test.macos+"'",
			).Replace(condition)+")")
			if got, want := strings.TrimSpace(said), fmt.Sprint(test.fails); err != nil || got != want {
				t.Errorf("the job fails: %s, want %s (%v)", got, want, err)
			}
		})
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

func TestOnlyANewCommentStartsTheWorkflowOfTheComment(t *testing.T) {
	if got, want := fmt.Sprint(read(t, "full-ci.yml").On), "map[issue_comment:map[types:[created]]]"; got != want {
		t.Errorf("the workflow starts on %s, want %s", got, want)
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
	run := func(id, attempt int, owner, branch, status, conclusion string) any {
		return map[string]any{
			"id": id, "run_attempt": attempt, "status": status, "conclusion": conclusion,
			"head_branch": branch, "head_repository": map[string]any{"full_name": owner + "/sample"},
			"html_url": fmt.Sprintf("https://example.com/runs/%d", id),
		}
	}
	list := func(of ...any) any { return map[string]any{"workflow_runs": append([]any{}, of...)} }
	runs := func(status, conclusion string) any { return list(run(5, 1, "fork", "feature-a", status, conclusion)) }
	others := []any{
		run(8, 1, "other", "feature-a", "completed", "success"), run(9, 1, "fork", "feature-b", "completed", "success"),
		map[string]any{"id": 10, "head_branch": "feature-a", "head_repository": nil},
	}
	jobs := func(more ...any) any {
		return map[string]any{"jobs": append([]any{
			map[string]any{"id": 6, "name": "check", "conclusion": nil}, map[string]any{"id": 7, "name": "full", "conclusion": "success"},
		}, more...)}
	}
	linuxAlone := jobs(
		map[string]any{"id": 11, "name": "Windows, ${{ matrix.part }}", "conclusion": "skipped"},
		map[string]any{"id": 12, "name": "macOS, ${{ matrix.part }}", "conclusion": "skipped"},
	)
	with := func(of ...any) answers {
		return answers{
			repository + "pulls/3": {map[string]any{"head": map[string]any{
				"sha": "abc", "ref": "feature-a", "repo": map[string]any{"full_name": "fork/sample"},
			}}},
			repository + "actions/workflows/ci.yml/runs?event=pull_request&head_sha=abc&per_page=100": of,
			repository + "actions/runs/5/jobs?per_page=100":                                           {linuxAlone},
			repository + "actions/jobs/7/rerun":                                                       {map[string]any{}},
		}
	}
	refused := with(runs("completed", "success"))
	delete(refused, repository+"actions/jobs/7/rerun")
	ended := with(runs("completed", "failure"))
	again := func(status string) any { return list(run(5, 2, "fork", "feature-a", status, "")) }
	goes := func(of ...any) answers {
		answers := with(again("in_progress"))
		answers[repository+"actions/runs/5/jobs?per_page=100"] = of
		return answers
	}
	windows := jobs(map[string]any{"id": 11, "name": "Windows, cmd-1", "conclusion": nil})
	macOS := jobs(map[string]any{"id": 12, "name": "macOS, tests-1", "conclusion": nil})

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
		"no run":                            {"run full CI", "owner", with(list()), true, false, 0, "no run"},
		"other pull requests of the commit": {"run full CI", "owner", with(list(append(others, run(5, 1, "fork", "feature-a", "completed", "success"))...)), false, true, 0, "https://example.com/runs/5"},
		"only others have the commit":       {"run full CI", "owner", with(list(others...)), true, false, 0, "no run"},
		"Windows already runs":              {"run full CI", "owner", goes(windows), false, false, 0, "already runs for abc: https://example.com/runs/5"},
		"macOS already runs":                {"run full CI", "owner", goes(macOS), false, false, 0, "already runs for abc: https://example.com/runs/5"},
		"the parts are not listed yet":      {"run full CI", "owner", goes(jobs(), windows), false, false, 1, "already runs for abc: https://example.com/runs/5"},
		"only check runs again":             {"run full CI", "owner", with(again("in_progress"), again("completed")), false, true, 1, "The full CI runs for abc: https://example.com/runs/5"},
		"it ended a second time":            {"run full CI", "owner", with(again("completed")), false, true, 0, "https://example.com/runs/5"},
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
