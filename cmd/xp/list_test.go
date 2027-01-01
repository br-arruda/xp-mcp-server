package main_test

import (
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	xp "github.com/br-arruda/xp-mcp-server/cmd/xp"
	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestListIterationsPrintsEveryIterationOpenAndClosedWithItsCountsAndStatusNarrowsIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "create", "iteration", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "--depends-on", "2", "Story three")
	closed, err := mustOpen(t, checkout).CloseIteration(core.IterationClosing{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "iterations")
	open, _, _ := runXP(t, checkout, "list", "iterations", "--status", "open")
	none, _, _ := runXP(t, checkout, "list", "iterations", "--project", "feature-a", "--status", "closed")

	date := core.LocalTime(closed.ClosedAt)
	want := "# Project feature-a\n\n" +
		"| NUMBER | STATUS | ENDING | CLOSED | IN PROGRESS | READY | BLOCKED | WAITING | DONE | DISCARDED | POINTS | POINTS DONE | ITEMS WITHOUT ESTIMATE | TITLE |\n" +
		"| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | closed | finished | " + date + " | 0 | 0 | 0 | 0 | 1 | 0 | 2 | 2 | 0 | First |\n" +
		"| 2 | open | - | - | 0 | 1 | 0 | 1 | 0 | 0 | 0 | 0 | 2 | Second |\n"
	if unpadded(listed) != want || stderr != "" || status != 0 {
		t.Errorf("xp list iterations: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	if !strings.Contains(open, "\n| 2 ") || strings.Contains(open, "\n| 1 ") {
		t.Errorf("xp list iterations --status open printed %q, want only iteration 2", open)
	}
	if !strings.Contains(none, "\n| 1 ") || strings.Contains(none, "\n| 2 ") {
		t.Errorf("xp list iterations --status closed printed %q, want only iteration 1", none)
	}
}

func TestListItemsPrintsTheStoriesAndSpikesInTheOrderOfTheBacklogAndStoriesOrSpikesOnlyOneType(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "create", "iteration", "Second")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story two")
	runXP(t, checkout, "create", "story", "--iteration", "2", "--acceptance-criteria", "- [x] It works.", "Story three")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "delete", "4")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "items"}, "# Project feature-a\n\n" +
			"| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
			"| 2 | spike | 1 | normal | ready | 30min | Spike one | |\n" +
			"| 1 | story | 1 | normal | done | 2 | Story one | |\n" +
			"| 3 | story | 2 | normal | ready | - | Story two | |\n"},
		{[]string{"list", "stories", "--status", "pending"}, "# Project feature-a\n\n" +
			"| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
			"| 3 | story | 2 | normal | ready | - | Story two | |\n"},
		{[]string{"list", "spikes", "--project", "feature-a"}, "# Project feature-a\n\n" +
			"| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
			"| 2 | spike | 1 | normal | ready | 30min | Spike one | |\n"},
		{[]string{"list", "items", "--iteration", "2"}, "# Project feature-a\n\n" +
			"| NUMBER | TYPE | ITERATION | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n" +
			"| 3 | story | 2 | normal | ready | - | Story two | |\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if unpadded(stdout) != run.want || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.want)
		}
	}
	_, stderr, status := runXP(t, checkout, "list", "items", "--status", "deleted")
	if want := `xp list: unknown item status "deleted"; use one of "pending", "in_progress", "done", "discarded", "blocked"` + "\n"; stderr != want || status != 1 {
		t.Errorf("xp list items --status deleted: error output %q, exit status %d; want %q and 1", stderr, status, want)
	}
}

func TestEveryListIsNarrowedByTheLocalDaysOfTheCreationAndOfTheConclusionBothEndsIncluded(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	xp.InZone(t, -3)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Story open")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	mustRun(t, checkout, "status", "--reason", "Not needed", "2", "discarded")
	mustRun(t, checkout, "close", "iteration", "2")
	// Of the first instant of the 16th and of the last of the 17th, where the person is.
	setField(t, recordPath("feature-a/stories/S001.md"), "created_at", "2026-12-16T03:00:00.000Z")
	setField(t, recordPath("feature-a/stories/S001.md"), "closed_at", "2026-12-18T02:59:59.999Z")
	setField(t, recordPath("feature-a/spikes/K002/README.md"), "created_at", "2026-12-16T02:59:59.999Z")
	setField(t, recordPath("feature-a/spikes/K002/README.md"), "closed_at", "2026-12-18")
	setField(t, recordPath("feature-a/stories/S003.md"), "created_at", "2026-12-17")
	setField(t, recordPath("feature-a/iterations/01.md"), "created_at", "2026-12-15")
	setField(t, recordPath("feature-a/iterations/02.md"), "created_at", "2026-12-16")
	setField(t, recordPath("feature-a/iterations/02.md"), "closed_at", "2026-12-18T03:00:00.000Z")

	for _, run := range []struct {
		args []string
		want []any
	}{
		{[]string{"items", "--created-since", "2026-12-16"}, []any{3.0, 1.0}},
		{[]string{"items", "--created-until", "2026-12-16"}, []any{1.0, 2.0}},
		{[]string{"items", "--created-since", "2026-12-16", "--created-until", "2026-12-16"}, []any{1.0}},
		{[]string{"items", "--closed-until", "2026-12-17"}, []any{1.0}},
		{[]string{"items", "--closed-since", "2026-12-18"}, []any{2.0}},
		{[]string{"stories", "--closed-since", "2026-12-17", "--created-until", "2026-12-17"}, []any{1.0}},
		{[]string{"spikes", "--closed-since", "2026-12-18", "--closed-until", "2026-12-18"}, []any{2.0}},
		{[]string{"iterations", "--created-since", "2026-12-16"}, []any{2.0}},
		{[]string{"iterations", "--created-until", "2026-12-15"}, []any{1.0}},
		{[]string{"iterations", "--closed-since", "2026-12-18"}, []any{2.0}},
		{[]string{"iterations", "--closed-until", "2026-12-17"}, nil},
	} {
		answer := decode(t, mustRun(t, checkout, slices.Concat([]string{"list"}, run.args, []string{"--output", "json"})...))
		listed, isOfItems := answer["items"].([]any)
		if !isOfItems {
			listed = answer["iterations"].([]any)
		}
		var numbers []any
		for _, each := range listed {
			numbers = append(numbers, each.(map[string]any)["number"])
		}
		if !reflect.DeepEqual(numbers, run.want) {
			t.Errorf("xp list %q answered %v, want %v", run.args, numbers, run.want)
		}
	}
	if none, want := mustRun(t, checkout, "list", "iterations", "--closed-until", "2026-12-17"), "# Project feature-a\n\nThere is no iteration of those days in this project.\n"; none != want {
		t.Errorf("xp list iterations of days with none printed %q, want %q", none, want)
	}
	_, stderr, status := runXP(t, checkout, "list", "items", "--closed-since", "yesterday")
	if want := `xp list: invalid value "yesterday" for flag -closed-since: give a day as 2026-12-17` + "\n"; stderr != want || status != 2 {
		t.Errorf("xp list items --closed-since yesterday: error output %q, exit status %d; want %q and 2", stderr, status, want)
	}
}

// projectWithOutcomes has in iteration 1 the stories 1, done last, 3, open, and 5, discarded, and the spike 2, done first; and
// in iteration 2 the spike 4, done between them.
func projectWithOutcomes(t *testing.T, checkout string) {
	t.Helper()
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Story open")
	mustRun(t, checkout, "create", "iteration", "Second")
	mustRun(t, checkout, "create", "spike", "--iteration", "2", "--uncertainties", "Why?", "--time-box", "1h", "Spike two")
	mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "- [x] It works.", "Story out")
	mustRun(t, checkout, "status", "--decisions", "- Files, because an editor opens them.", "--result", "It signs\tin.", "1", "done")
	mustRun(t, checkout, "status", "--findings", "It does.", "--decisions", "none", "--result", "A report.", "2", "done")
	mustRun(t, checkout, "status", "--findings", "Because.", "--decisions", "none", "--result", "Another.", "4", "done")
	mustRun(t, checkout, "status", "--reason", "Not needed", "5", "discarded")
	setField(t, recordPath("feature-a/stories/S001.md"), "closed_at", "2026-12-17T10:00:00.000Z")
	setField(t, recordPath("feature-a/spikes/K002/README.md"), "closed_at", "2026-12-15T10:00:00.000Z")
	setField(t, recordPath("feature-a/spikes/K004/README.md"), "closed_at", "2026-12-16T10:00:00.000Z")
	setField(t, recordPath("feature-a/stories/S005.md"), "closed_at", "2026-12-14T10:00:00.000Z")
}

func TestAListOfSectionsHasTheItemsInTheOrderInWhichTheyWereDoneAndThenWhatIsOpen(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithOutcomes(t, checkout)
	const (
		project = "# Project feature-a\n"
		first   = "\n# Spike 2: Spike one\n"
		last    = "\n# Story 1: Story one\n"
	)

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"items", "--only", "decisions,result", "--iteration", "1"}, project +
			first + "\n## Decisions\n\nnone\n\n## Result\n\nA report.\n" +
			last + "\n## Decisions\n\n- Files, because an editor opens them.\n\n## Result\n\nIt signs\tin.\n" +
			"\n# Story 3: Story open (ready)\n" +
			"\n# Story 5: Story out (discarded)\n"},
		{[]string{"items", "--only", "decisions", "--iteration", "1", "--status", "done"}, project +
			first + "\n## Decisions\n\nnone\n" + last + "\n## Decisions\n\n- Files, because an editor opens them.\n"},
		{[]string{"spikes", "--only", "findings"}, project +
			first + "\n## Findings\n\nIt does.\n" + "\n# Spike 4: Spike two\n\n## Findings\n\nBecause.\n"},
		{[]string{"spikes", "--only", "Findings", "--closed-since", "2026-12-16"}, project + "\n# Spike 4: Spike two\n\n## Findings\n\nBecause.\n"},
		{[]string{"stories", "--only", "result", "--iteration", "2"}, project + "\nThere is no story to list in this project.\n"},
	} {
		if listed := mustRun(t, checkout, append([]string{"list"}, run.args...)...); listed != run.want {
			t.Errorf("xp list %q printed\n%s\nwant\n%s", run.args, listed, run.want)
		}
	}
}

func TestAnItemDoneBeforeThereWereDecisionsAndResultsSaysThatItHasNone(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	setField(t, story, "status", "done\nclosed_at: 2026-12-01")
	changeBody(t, story, storyText+"\n## Result\n\n## Notes, by hand\n\nSlow.\n")

	for only, want := range map[string]string{
		"decisions,result":                       "\nIt has no \"decisions\" and no \"result\".\n",
		"result, notes by hand":                  "",
		"notes, by hand":                         "\n## Notes, by hand\n\nSlow.\n",
		"Acceptance-criteria, result, decisions": "\n## Acceptance criteria\n\n- [x] It works.\n\nIt has no \"result\" and no \"decisions\".\n",
	} {
		printed, stderr, status := runXP(t, checkout, "list", "items", "--only", only)
		if want == "" {
			if refused := `xp list: no story, spike or bug chosen has a section "notes by hand"; they have "Acceptance criteria", "Notes, by hand"` + "\n"; printed != "" || stderr != refused || status != 1 {
				t.Errorf("xp list items --only %q printed %q, error output %q, exit status %d; want nothing, %q and 1", only, printed, stderr, status, refused)
			}
			continue
		}
		if want = "# Project feature-a\n\n# Story 1: Story one\n" + want; printed != want {
			t.Errorf("xp list items --only %q printed\n%s\nwant\n%s", only, printed, want)
		}
	}
}

func TestAListOfSectionsSaysWhichFileCouldNotBeReadAndNotThatItHasNoSection(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	writeFile(t, story, "No fields."+storyText)

	listed := mustRun(t, checkout, "list", "items", "--only", "result")
	asJSON := decode(t, mustRun(t, checkout, "list", "items", "--only", "result", "--output", "json"))["items"].([]any)[0].(map[string]any)

	if strings.Contains(listed, "It has no") || !strings.Contains(listed, "\n\nIts sections cannot be read; what to correct in its file is below.\n\n**To correct by hand:**\n\n- "+xp.Inline(story+":1: ")) {
		t.Errorf("xp list items --only printed\n%s\nwant that the sections of story 1 cannot be read, and what to correct", listed)
	}
	if asJSON["is_unreadable"] != true || asJSON["missing_sections"] != nil {
		t.Errorf("xp list items --only --output json answered %v, want its text unread and no section missing", asJSON)
	}
}

func TestAListOfSectionsForAProgramHasTheItemsOfTheListWithTheirSections(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithOutcomes(t, checkout)
	changeBody(t, recordPath("feature-a/stories/S003.md"), storyText+"\n## Notes\n\nSlow.\n")

	for _, format := range []string{"json", "yaml"} {
		answer := decodeOutput(t, format, mustRun(t, checkout, "list", "stories", "--only", "result,notes", "--output", format))

		item := func(number float64, title, status string, more map[string]any) any {
			all := map[string]any{"number": number, "title": title, "type": "story", "priority": "normal", "iteration": 1.0, "status": status}
			maps.Copy(all, more)
			return all
		}
		want := map[string]any{"project": "feature-a", "items": []any{
			item(1, "Story one", "done", map[string]any{"points": 2.0, "result": "It signs\tin.", "missing_sections": []any{"notes"}}),
			item(3, "Story open", "pending", map[string]any{"other_sections": []any{map[string]any{"heading": "Notes", "text": "Slow."}}, "missing_sections": []any{"result"}}),
			item(5, "Story out", "discarded", map[string]any{"missing_sections": []any{"result", "notes"}}),
		}}
		if !reflect.DeepEqual(answer, want) {
			t.Errorf("xp list stories --only --output %s answered\n%v\nwant\n%v", format, answer, want)
		}
	}
}

// setField changes a field of a record as a person does.
func setField(t *testing.T, path, name, value string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile("(?m)^" + name + ": .*$")
	if !line.Match(content) {
		t.Fatalf("%s has no field %s:\n%s", path, name, content)
	}
	writeFile(t, path, string(line.ReplaceAll(content, []byte(name+": "+value))))
}

// setTitle changes the title of a record as a person does.
func setTitle(t *testing.T, path, title string) {
	t.Helper()
	above, body := splitRecord(t, path)
	fields, _, _ := strings.Cut(above, "\n---\n# ")
	writeFile(t, path, fields+"\n---\n# "+title+"\n"+body)
}

func TestListProjectsPrintsTheProjectsOfTheOrganization(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	none, _, _ := runXP(t, checkout, "list", "projects")
	runXP(t, checkout, "create", "project", "feature-a")
	runXP(t, checkout, "create", "project", "feature-b")

	listed, stderr, status := runXP(t, checkout, "list", "projects")

	if want := "# Projects\n\nThere is no project in the organization.\n"; none != want {
		t.Errorf("xp list projects without projects printed %q, want %q", none, want)
	}
	if want := "# Projects\n\n| LABEL     |\n| --------- |\n| feature-a |\n| feature-b |\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
}

func TestListProjectsListsAProjectThatIsNotOfThisRepositoryWithItsProblem(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "--separate", "feature-a")
	if err := os.MkdirAll(recordPath("feature-b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath("feature-b/project.md"), []byte("---\nrepository: other.example/acme/sample\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	listed, stderr, status := runXP(t, checkout, "list", "projects")
	asJSON := mustRun(t, checkout, "list", "projects", "--output", "json")

	problem := `project "feature-b" belongs to the repository other.example/acme/sample, not to example.com/acme/sample`
	if want := "# Projects\n\n| LABEL     |\n| --------- |\n| feature-a |\n| feature-b |\n\n**To correct by hand:**\n\n- " + problem + "\n"; listed != want || stderr != "" || status != 0 {
		t.Errorf("xp list projects: printed %q, error output %q, exit status %d; want %q, nothing and 0", listed, stderr, status, want)
	}
	want := map[string]any{"projects": []any{
		map[string]any{"label": "feature-a"}, map[string]any{"label": "feature-b", "problems": []any{problem}},
	}}
	if printed := decodeOutput(t, "json", asJSON); !reflect.DeepEqual(printed, want) {
		t.Errorf("xp list projects --output json printed %q, want %v", asJSON, want)
	}
}

func TestARecordThatHasToBeCorrectedIsSaidByEveryListThatHasIt(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	story := recordPath("feature-a/stories/S001.md")
	content, err := os.ReadFile(story)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(story, []byte(strings.Replace(string(content), "pending", "waiting", 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"backlog"}, {"list", "items"}, {"list", "iterations"}, {"show", "iteration", "1"}, {"show", "1"}} {
		if printed := mustRun(t, checkout, args...); !strings.Contains(printed, "\n\n**To correct by hand:**\n\n- "+xp.Inline(story+":2: ")) {
			t.Errorf("xp %v printed %q, want what to correct in %s", args, printed, story)
		}
	}
}

func TestAListWithNothingInItSaysSoInsteadOfPrintingAnEmptyTable(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	runXP(t, checkout, "create", "project", "feature-a")

	for _, run := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "iterations"}, "# Project feature-a\n\nThere is no iteration in this project.\n"},
		{[]string{"list", "iterations", "--status", "closed"}, "# Project feature-a\n\nThere is no closed iteration in this project.\n"},
		{[]string{"list", "items"}, "# Project feature-a\n\nThere is no story, spike or bug to list in this project.\n"},
		{[]string{"list", "stories"}, "# Project feature-a\n\nThere is no story to list in this project.\n"},
		{[]string{"list", "spikes", "--status", "done"}, "# Project feature-a\n\nThere is no spike to list in this project.\n"},
	} {
		stdout, stderr, status := runXP(t, checkout, run.args...)

		if unpadded(stdout) != run.want || stderr != "" || status != 0 {
			t.Errorf("xp %v: printed %q, error output %q, exit status %d; want %q, nothing and 0", run.args, stdout, stderr, status, run.want)
		}
	}
}

func mustOpen(t *testing.T, checkout string) core.Workspace {
	t.Helper()
	workspace, err := core.OpenWorkspace(checkout, "")
	if err != nil {
		t.Fatal(err)
	}
	return workspace
}

func TestShowIterationPrintsOneIterationWholeWithAllItsItemsInOrder(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := projectWithAStory(t, checkout, "feature-a")
	addSpike(t, workspace, "feature-a")
	runXP(t, checkout, "status", "--decisions", "none", "--result", "It is kept.", "1", "done")
	runXP(t, checkout, "status", "--reason", "Not needed", "2", "discarded")
	runXP(t, checkout, "create", "iteration", "Second")
	closed, err := workspace.CloseIteration(core.IterationClosing{Number: "1", Reason: "Spike 2 was not needed"})
	if err != nil {
		t.Fatal(err)
	}

	shown, stderr, status := runXP(t, checkout, "show", "iteration", "1")
	empty, _, _ := runXP(t, checkout, "show", "iteration", "--project", "feature-a", "2")
	_, unknown, unknownStatus := runXP(t, checkout, "show", "iteration", "9")

	want := "# Iteration 1: First\n\n- **Status:** closed\n- **Created:** " + core.LocalTime(closed.CreatedAt) + "\n- **Closed:** " + core.LocalTime(closed.ClosedAt) + ", ended\n" +
		"- **Reason:** Spike 2 was not needed\n- **Points:** 2 of 2 done\n- **File:** " + xp.Inline(closed.Path) + "\n\n" +
		"| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | story | normal | done | 2 | Story one | |\n" +
		"| 2 | spike | normal | discarded | 30min | Spike one | |\n"
	if unpadded(shown) != want || stderr != "" || status != 0 {
		t.Errorf("xp show iteration 1: printed %q, error output %q, exit status %d; want %q, nothing and 0", shown, stderr, status, want)
	}
	if want := "- **Status:** open\n"; !strings.Contains(empty, want) || !strings.HasSuffix(empty, "\nThere is no story, spike or bug in this iteration.\n") {
		t.Errorf("xp show iteration 2 printed %q, want it open and saying it has no story, spike or bug", empty)
	}
	if want := `xp show: iteration 9 does not exist in project "feature-a"` + "\n"; unknown != want || unknownStatus != 1 {
		t.Errorf("xp show iteration 9: error output %q, exit status %d; want %q and 1", unknown, unknownStatus, want)
	}
}

func TestShowIterationDrawsTheTracksOfWhatIsOpenAndItsHelpSaysTheirLimits(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	projectWithAStory(t, checkout, "feature-a")
	for _, needs := range []string{"1", "", "1,3"} {
		mustRun(t, checkout, "create", "story", "--iteration", "1", "--acceptance-criteria", "a", "--depends-on", needs, "a")
	}

	mustRun(t, checkout, "status", "--by", "ana", "1", "in_progress")
	started, err := mustOpen(t, checkout).ReadItem(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	shown := mustRun(t, checkout, "show", "iteration", "1")
	help := mustRun(t, checkout, "show", "iteration", "--help")

	want := "| NUMBER | TYPE | PRIORITY | STATUS | ESTIMATE | TITLE | NEEDS |\n| --- | --- | --- | --- | --- | --- | --- |\n" +
		"| 1 | story | normal | in progress | 2 | Story one | |\n" +
		"| 3 | story | normal | ready | - | a | |\n" +
		"| 2 | story | normal | waiting | - | a | 1 |\n" +
		"| 4 | story | normal | waiting | - | a | 1, 3 |\n" +
		"\n**In progress:**\n\n- 1: " + core.StartInWords("laptop", "ana", started.Holder, started.StartedAt) + "\n" +
		"\n**Tracks** (what is after a `>` waits for all that is right before it; what no line puts in sequence can go in parallel):\n\n- 1 > 2\n- 1, 3 > 4\n"
	if !strings.HasSuffix(unpadded(shown), "\n\n"+want) {
		t.Errorf("xp show iteration 1 printed %q, want it to end with %q", shown, want)
	}
	if !strings.Contains(help, "A number in more than one line is the same item") {
		t.Errorf("xp show iteration --help printed %q, want the limits of the tracks", help)
	}
}
