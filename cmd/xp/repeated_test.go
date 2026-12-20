package main_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestCriteriaAndUncertaintiesGivenMoreThanOnceAreAllKeptAsAListInTheirOrder(t *testing.T) {
	for _, run := range []struct {
		name  string
		given []string
		want  string
	}{
		{"once", []string{"It prints\nthe type."}, "It prints\nthe type."},
		{"three times", []string{"It prints the type.", "It sorts.", "It filters."}, "- It prints the type.\n- It sorts.\n- It filters."},
		{"of several lines", []string{"It prints:\n\n```\na\n```\n", "It sorts."}, "- It prints:\n\n  ```\n  a\n  ```\n- It sorts."},
		{"already a list", []string{"- It prints.\n- It sorts.", "It filters."}, "- It prints.\n- It sorts.\n- It filters."},
		{"with an empty one", []string{"", "It filters."}, "- It filters."},
	} {
		t.Run(run.name, func(t *testing.T) {
			gittest.IsolateFromTheUser(t)
			checkout := gittest.NewCheckout(t, origin)
			mustRun(t, checkout, "create", "project", "feature-a")
			mustRun(t, checkout, "create", "iteration", "First")
			repeated := func(command []string, name string, last ...string) []string {
				for _, value := range run.given {
					command = append(command, name, value)
				}
				return append(command, last...)
			}

			mustRun(t, checkout, repeated([]string{"create", "story", "--iteration", "1"}, "--acceptance-criteria", "Story")...)
			mustRun(t, checkout, repeated([]string{"create", "spike", "--iteration", "1", "--time-box", "2h"}, "--uncertainties", "Spike")...)
			mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "Before.", "Edited")
			mustRun(t, checkout, repeated([]string{"edit"}, "--acceptance-criteria", "3")...)

			for number, heading := range map[string]string{"1": "Acceptance criteria", "2": "Uncertainties", "3": "Acceptance criteria"} {
				wanted := run.want
				if heading == "Acceptance criteria" {
					wanted = records.MarkCriteria(run.want, nil, nil, "")
				}
				if text, want := mustRun(t, checkout, "show", "--only", heading, number), "\n\n## "+heading+"\n\n"+wanted+"\n"; !strings.HasSuffix(text, want) {
					t.Errorf("the text of %s is\n%s\nwant\n%s", number, text, want)
				}
			}
		})
	}
}

func TestCriteriaThatAreAllEmptyAreRefusedAsAnEmptyOneIs(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")

	_, once, _ := runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "", "Story")
	_, twice, status := runXP(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "", "--acceptance-criteria", "", "Story")

	if twice != once || status != 1 {
		t.Errorf("two empty criteria: error output %q, exit status %d; want %q and 1", twice, status, once)
	}
}

func TestTheHelpSaysWhichFlagsMakeAList(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)

	for command, times := range map[string]int{"create story": 1, "create spike": 1, "edit": 2} {
		if shown := mustRun(t, checkout, append(strings.Fields(command), "--help")...); strings.Count(shown, "; given more than once, each is an item of a list") != times {
			t.Errorf("xp %s --help printed %q, want %d flags that make a list", command, shown, times)
		}
	}
}

func TestAnyOtherFlagGivenTwiceIsRefusedInEveryCommandNamingIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	before := mustRun(t, checkout, "show", "1")

	for command, flag := range map[string]string{
		"backlog --project feature-a --project feature-b":        "project",
		"backlog --sort status --sort=priority":                  "sort",
		"backlog --type story --type spike":                      "type",
		"check -project feature-a --project feature-a":           "project",
		"list projects --output json --output yaml":              "output",
		"list iterations --status open --status closed":          "status",
		"list items --iteration 1 --iteration 2":                 "iteration",
		"show --output json --output yaml 1":                     "output",
		"show --deleted --deleted=false 1":                       "deleted",
		"show iteration --output json --output yaml 1":           "output",
		"show --output json --output yaml iteration 1":           "output",
		"show --only result --only decisions 1":                  "only",
		"show iteration --only goal --only review 1":             "only",
		"show settings --output json --output yaml":              "output",
		"create project --output json --output yaml b":           "output",
		"create iteration --project a --project b Next":          "project",
		"create story --points 3 --points 5 Story":               "points",
		"create spike --time-box 2h --time-box 3h Spike":         "time-box",
		"edit --title One --title Two 1":                         "title",
		"edit --depends-on 2 --depends-on 3 1":                   "depends-on",
		"edit text --from a.md --from b.md 1":                    "from",
		"edit --from a.md --from b.md text 1":                    "from",
		"edit settings --mode user --mode fixed language":        "mode",
		"move --iteration 1 --iteration 2 1":                     "iteration",
		"status --by ana --by bob 1 in_progress":                 "by",
		"status --findings One. --findings Two. 1 done":          "findings",
		"close iteration --reason One --reason Two 1":            "reason",
		"close --reason One --reason Two iteration 1":            "reason",
		"delete --project feature-a --project feature-b 1":       "project",
		"recover --project feature-a --project feature-b 1 done": "project",
		"sync --output json --output yaml":                       "output",
		"setup --skill-name one --skill-name two":                "skill-name",
	} {
		args := strings.Fields(command)

		stdout, stderr, status := runXP(t, checkout, args...)

		want := "xp " + args[0] + ": --" + flag + " is given more than once; give it only once\n"
		if stdout != "" || stderr != want || status != 2 {
			t.Errorf("xp %s: printed %q, error output %q, exit status %d; want nothing, %q and 2", command, stdout, stderr, status, want)
		}
	}
	if after := mustRun(t, checkout, "show", "1"); after != before {
		t.Errorf("the story is now\n%s\nwant it as it was\n%s", after, before)
	}
}

func TestTheUsageSaysWhichFlagsMayBeGivenMoreThanOnce(t *testing.T) {
	gittest.IsolateFromTheUser(t)

	usage := mustRun(t, gittest.NewCheckout(t, origin), "--help")

	if !strings.Contains(usage, "\nA flag is given only once, except --acceptance-criteria, --uncertainties, --tag and --program.\n") {
		t.Errorf("xp --help printed %q, want which flags may be repeated", usage)
	}
}
