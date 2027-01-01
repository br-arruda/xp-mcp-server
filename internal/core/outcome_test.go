package core_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const fullSHA = "ab91224f81887ed5fc978e4699bdaef62f7537c8"

func conclude(workspace core.Workspace, t *testing.T, change core.StatusChange) (core.Item, error) {
	t.Helper()
	change.Version, change.Status = readItem(t, workspace, change.Number).Version, "done"
	return workspace.ChangeItemStatus(change)
}

func changeFields(workspace core.Workspace, t *testing.T, number string, fields map[string]any) (core.Item, error) {
	t.Helper()
	return workspace.ChangeItem(core.ItemChange{Number: number, Version: readItem(t, workspace, number).Version, Fields: fields})
}

func TestDoneIsRefusedWithoutTheResultAndWithoutTheDecisionsOrTheWordThatThereWereNone(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createSpike(t, workspace, "1", "Spike")
	for number, itemType := range map[string]string{"1": "story", "2": "spike"} {
		findings := ""
		if itemType == "spike" {
			findings = "It does."
		}
		before := files(t)
		_, noResult := conclude(workspace, t, core.StatusChange{Number: number, Findings: findings, Decisions: "none"})
		_, noDecisions := conclude(workspace, t, core.StatusChange{Number: number, Findings: findings, Result: "It works."})
		checkRefused(t, "done", noResult, "concluding a "+itemType+` needs the argument "result": `, "permalinks")
		checkRefused(t, "done", noDecisions, "concluding a "+itemType+` needs the argument "decisions": `, "with its reason", "the word none")
		checkSameFiles(t, before)

		done, err := conclude(workspace, t, core.StatusChange{Number: number, Findings: findings, Result: "It works.", Decisions: "- Files, because an editor opens them."})

		if err != nil || done.Status != "done" || done.Result != "It works." || done.Decisions != "- Files, because an editor opens them." || done.Findings != findings {
			t.Errorf("done = %+v, %v, want its decisions and its result", done, err)
		}
	}
	if text := readText(t, workspace, core.ItemName{Number: "1"}).Text; text != "\n## Acceptance criteria\n\n- [x] It works.\n\n## Decisions\n\n- Files, because an editor opens them.\n\n## Result\n\nIt works.\n" {
		t.Errorf("text = %q, want the decisions and the result in sections of their own", text)
	}
}

func TestAnItemWithNoDecisionSaysItInAFieldAndHasNoSuchSection(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")

	done, err := conclude(workspace, t, core.StatusChange{Number: "1", Result: "It works.", Decisions: "none"})

	content := files(t)["projects/sample/stories/S001.md"]
	if err != nil || done.Decisions != "none" || !strings.Contains(content, "\ndecisions: none\n") || strings.Contains(content, "## Decisions") {
		t.Errorf("done = %+v, %v, in the file\n%s\nwant the field and no section", done, err, content)
	}
}

func TestWhatWasWrittenWhileTheItemWasInProgressIsNotGivenAgain(t *testing.T) {
	workspace := newProject(t)
	for _, title := range []string{"By the tool", "By hand", "None", "None and then one"} {
		createStory(t, workspace, "1", title)
	}
	_, decided := changeFields(workspace, t, "1", map[string]any{"decisions": "- One.", "result": "It works."})
	writeByHand(t, "sample/stories/S002.md", files(t)["projects/sample/stories/S002.md"]+"\n## Decisions\n\n- One.\n\n## Result\n\nIt works.\n")
	_, said := changeFields(workspace, t, "3", map[string]any{"decisions": "none"})
	if _, err := changeFields(workspace, t, "4", map[string]any{"decisions": "none"}); err != nil {
		t.Fatal(err)
	}
	if decided != nil || said != nil {
		t.Fatalf("ChangeItem() errors = %v and %v", decided, said)
	}
	before := files(t)
	for _, over := range []struct {
		field  string
		change core.StatusChange
	}{
		{"decisions", core.StatusChange{Number: "1", Decisions: "- Only the last."}}, {"decisions", core.StatusChange{Number: "1", Decisions: "none"}},
		{"result", core.StatusChange{Number: "1", Result: "Other."}}, {"result", core.StatusChange{Number: "2", Result: "Other."}},
	} {
		_, err := conclude(workspace, t, over.change)
		checkRefused(t, "done over the "+over.field+" of the item", err, `the argument "`+over.field+`" would replace what story `+over.change.Number+" already has",
			"leave it out", "change_item or xp edit")
	}
	checkSameFiles(t, before)

	for _, change := range []core.StatusChange{{Number: "1"}, {Number: "2"}, {Number: "3", Result: "It works."}, {Number: "4", Decisions: "- One.", Result: "It works."}} {
		done, err := conclude(workspace, t, change)
		want := "- One."
		if change.Number == "3" {
			want = "none"
		}
		if err != nil || done.Decisions != want || done.Result != "It works." {
			t.Errorf("done = %+v, %v, want the decisions %q and the result", done, err, want)
		}
	}
}

func TestADecisionAfterTheWordThatThereWereNoneTakesItsPlaceAndAnEmptyOneTakesTheSectionAway(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	before := readText(t, workspace, core.ItemName{Number: "1"}).Text
	for _, step := range []struct{ given, text string }{
		{"none", before}, {"- One.", before + "\n## Decisions\n\n- One.\n"}, {"none", before}, {"- One.", before + "\n## Decisions\n\n- One.\n"}, {"", before},
	} {
		changed, err := changeFields(workspace, t, "1", map[string]any{"decisions": step.given})

		text := readText(t, workspace, core.ItemName{Number: "1"}).Text
		hasField := strings.Contains(files(t)["projects/sample/stories/S001.md"], "decisions: none")
		if err != nil || changed.Decisions != step.given || text != step.text || hasField != (step.given == "none") {
			t.Errorf("with %q, item = %+v, %v and text %q, want %q", step.given, changed, err, text, step.text)
		}
	}
}

func TestTheOutcomeIsGivenOnlyToWhatIsDone(t *testing.T) {
	workspace := newProject(t)
	version := createStory(t, workspace, "1", "Story").Version
	for _, status := range []string{"in_progress", "discarded"} {
		reason := map[string]string{"discarded": "Obsolete"}[status]
		_, decisions := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: status, Reason: reason, Decisions: "none"})
		_, result := workspace.ChangeItemStatus(core.StatusChange{Number: "1", Version: version, Status: status, Reason: reason, Result: "a"})
		checkRefused(t, status, decisions, `the argument "decisions" applies only to the change to done`)
		checkRefused(t, status, result, `the argument "result" applies only to the change to done`)
	}
	discarded := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "discarded", Reason: "Obsolete"})
	if discarded.Status != "discarded" || discarded.Decisions != "" || discarded.Result != "" {
		t.Errorf("discarded = %+v, want it with neither", discarded)
	}
}

func TestWhatWasDoneBeforeThereWereTheseSectionsIsNoProblem(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	replaceByHand(t, "sample/stories/S001.md", "status: pending", "status: done\nclosed_at: 2026-12-01")

	check, err := workspace.Check("")

	if err != nil || len(check.Problems) > 0 || len(readBacklog(t, workspace).Problems) > 0 {
		t.Errorf("Check() = %+v, %v, want no problem", check, err)
	}
	if _, err := workspace.ChangeText(core.TextChange{Number: "1", Append: true, Text: "## Notes\n\nSlow.\n"}); err != nil {
		t.Errorf("ChangeText() error = %v, want the notes written", err)
	}
	closeIteration(t, workspace, core.IterationClosing{Number: "1"})
}

func TestALinkToTheRepositoriesHasTheFullCommitAndTheOthersAreFree(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "Story")
	configure(t, "[organizations.acme]\nremote = \"git@records.example.com:acme/records.git\"\n")
	workspace = openWorkspace(t, checkout)
	for _, link := range []string{
		"https://example.com/acme/repo/blob/" + fullSHA + "/a.go#L10-L20", "https://example.com/acme/repo/commit/" + fullSHA + ".",
		"https://records.example.com/acme/records/tree/" + fullSHA, "https://example.com/acme/repo/pull/13", "https://example.com/acme/repo/issues/2",
		"https://example.com/acme/repo/-/raw/" + fullSHA + "/a", "**https://example.com/acme/repo/blame/" + fullSHA + "/a**", "https://example.com/acme/repo/commit/" + fullSHA + ".patch",
		"_https://example.com/acme/repo/commit/" + fullSHA + "_", "https://example.com/acme/repo/commit/" + fullSHA + "'s",
		"https://docs.example.org/blob/main/a", "https://example.com/acme/repository/blob/main/a", "[a](https://example.com/acme/repo/-/blob/" + fullSHA + "/a)",
	} {
		if _, err := changeFields(workspace, t, "1", map[string]any{"decisions": "- One: " + link, "result": link}); err != nil {
			t.Errorf("ChangeItem() with %s error = %v, want it written", link, err)
		}
	}
	before := files(t)
	for link, reference := range map[string]string{
		"https://example.com/acme/repo/blob/master/a.go#L10": "master", "https://example.com/acme/repo/tree/feat/x": "feat",
		"https://example.com/acme/repo/commit/ab91224": "ab91224", "https://Example.com:8443/Acme/repo/-/blob/main/a": "main",
		"https://example.com/acme/repo/blame/main/a": "main", "https://example.com/acme/repo/raw/main/a": "main", "https://example.com/acme/repo/-/raw/main/a": "main",
		"https://example.com/acme/repo/-/blame/main/a": "main", "https://example.com/acme/repo/blob/" + fullSHA + "-branch/a": fullSHA + "-branch",
		"https://example.com/acme/repo/blob/refs/heads/main/a":                           "refs",
		"https://records.example.com/acme/records/blob/main/repo/sample/stories/S001.md": "main",
	} {
		for _, field := range []string{"decisions", "result"} {
			_, err := changeFields(workspace, t, "1", map[string]any{field: "See [it](" + link + ")."})
			checkRefused(t, field+" with "+link, err, "the link "+link+" goes to "+fmt.Sprintf("%q", reference), "the full commit")
		}
	}
	checkSameFiles(t, before)
}

func TestALinkToABranchIsRefusedByEveryWayOfWritingAndWhatWasDoneWithOneStays(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createStory(t, workspace, "1", "By hand")
	const link, says = "https://example.com/acme/repo/blob/master/a.go", `goes to "master"`
	const result = "\n## Result\n\n" + link + "\n"
	text := readText(t, workspace, core.ItemName{Number: "1"})
	file, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}
	before := files(t)

	_, status := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: link})
	checkRefused(t, "ChangeItemStatus()", status, says)
	checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: text.Text + result})), says)
	checkRefused(t, "ChangeItemFile()", errorOf(workspace.ChangeItemFile(core.FileChange{Number: "1", Read: file.Content, Content: file.Content + result})),
		fmt.Sprintf("line %d: the link ", strings.Count(file.Content, "\n")+4), says)
	checkSameFiles(t, before)

	writeByHand(t, "sample/stories/S002.md", before["projects/sample/stories/S002.md"]+result)
	if _, err := changeFields(workspace, t, "2", map[string]any{"title": "Other"}); err != nil {
		t.Errorf("ChangeItem() of another field error = %v", err)
	}
	_, done := conclude(workspace, t, core.StatusChange{Number: "2", Decisions: "none"})
	checkRefused(t, "done with what was written by hand", done, says)
	replaceByHand(t, "sample/stories/S002.md", "status: pending", "status: done\nclosed_at: 2026-12-01")
	if _, err := workspace.ChangeText(core.TextChange{Number: "2", Append: true, Text: "## Notes\n\nSlow.\n"}); err != nil {
		t.Errorf("ChangeText() of a done one error = %v, want its notes written", err)
	}
}

func TestBlanksAreNoOutcomeAndNoneIsTheWordHoweverItIsWritten(t *testing.T) {
	workspace := newProject(t)
	for _, title := range []string{"a", "b", "c"} {
		createStory(t, workspace, "1", title)
	}
	before := files(t)
	for _, blank := range []string{"  ", "\n", "\t\n \n"} {
		_, result := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: blank})
		checkRefused(t, "done with a blank result", result, `needs the argument "result"`)
		_, decisions := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: blank, Result: "It works."})
		checkRefused(t, "done with blank decisions", decisions, `needs the argument "decisions"`)
	}
	checkSameFiles(t, before)
	for number, none := range map[string]string{"1": "None", "2": "none ", "3": "\nNONE\n"} {
		done, err := conclude(workspace, t, core.StatusChange{Number: number, Decisions: none, Result: "It works."})
		if err != nil || done.Decisions != "none" || strings.Contains(readText(t, workspace, core.ItemName{Number: number}).Text, "## Decisions") {
			t.Errorf("done with the decisions %q = %+v, %v, want the word and no section", none, done, err)
		}
	}
}

func TestADoneItemGainsNoSecondSectionAndOneThatItHadStopsNothing(t *testing.T) {
	workspace := newProject(t)
	for _, title := range []string{"Now", "Before"} {
		number := fmt.Sprint(createStory(t, workspace, "1", title).Number)
		changeStatus(t, workspace, core.StatusChange{Number: number, Status: "done", Decisions: "- One."})
	}
	const again = "\n## Result\n\nAnd more.\n"
	writeByHand(t, "sample/stories/S002.md", files(t)["projects/sample/stories/S002.md"]+again)
	for _, number := range []string{"1", "2"} {
		for _, section := range []string{again, "\n## Decisions\n\n- Two.\n"} {
			_, err := workspace.ChangeText(core.TextChange{Number: number, Append: true, Text: section})
			checkRefused(t, "ChangeText() of "+number, err, "never changes again")
			file, readErr := workspace.ReadItemFile(core.ItemName{Number: number})
			if readErr != nil {
				t.Fatal(readErr)
			}
			_, err = workspace.ChangeItemFile(core.FileChange{Number: number, Read: file.Content, Content: file.Content + section})
			checkRefused(t, "ChangeItemFile() of "+number, err, "never changes again")
		}
		if _, err := workspace.ChangeText(core.TextChange{Number: number, Append: true, Text: "## Notes\n\nSlow.\n"}); err != nil {
			t.Errorf("ChangeText() of the notes of %s error = %v", number, err)
		}
	}
	if check, err := workspace.Check(""); err != nil || len(check.Problems) > 0 {
		t.Errorf("Check() = %+v, %v, want no problem", check, err)
	}
}

const saysBoth = `the field "decisions" says none, and the section "## Decisions" has some; take out the one that is wrong`

func TestNoWriteLeavesTheWordThatThereWereNoDecisionsBesideSome(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	if _, err := changeFields(workspace, t, "1", map[string]any{"decisions": "none"}); err != nil {
		t.Fatal(err)
	}
	const section = "\n## Decisions\n\n- One.\n"
	before, text := files(t), readText(t, workspace, core.ItemName{Number: "1"})
	file, err := workspace.ReadItemFile(core.ItemName{Number: "1"})
	if err != nil {
		t.Fatal(err)
	}

	checkRefused(t, "ChangeText()", errorOf(workspace.ChangeText(core.TextChange{Number: "1", Version: text.Version, Text: text.Text + section})), saysBoth)
	checkRefused(t, "ChangeItemFile()", errorOf(workspace.ChangeItemFile(core.FileChange{Number: "1", Read: file.Content, Content: file.Content + section})), "line ", saysBoth)

	checkSameFiles(t, before)
	writeByHand(t, "sample/stories/S001.md", file.Content+section)
	if check, err := workspace.Check(""); err != nil || len(check.Problems) != 1 || !strings.Contains(check.Problems[0], "S001.md:") || !strings.Contains(check.Problems[0], saysBoth) {
		t.Errorf("Check() = %+v, %v, want the line and the way out", check, err)
	}
}

func TestDecisionsOfOneHostBesideTheWordOfAnotherThatThereWereNoneAreShown(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "Story")
	there := h.on(t, "there")
	readItem(t, there, "1")
	back := h.away(t)
	changeStatus(t, there, core.StatusChange{Number: "1", Status: "done"})
	here = h.on(t, "here")
	if _, err := changeFields(here, t, "1", map[string]any{"decisions": "- One."}); err != nil {
		t.Fatal(err)
	}
	back()
	if _, err := here.Sync(); err != nil {
		t.Fatal(err)
	}
	there = h.on(t, "there")
	if _, err := there.Sync(); err != nil {
		t.Fatal(err)
	}

	item := readItem(t, there, "1")

	if item.Status != "done" || len(item.Problems) != 1 || !strings.Contains(item.Problems[0], saysBoth) {
		t.Errorf("the item after the two hosts = %+v, want both said", item)
	}
}

func TestACommitOfTheRepositoryIsNamedByItsLink(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	full := strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "HEAD"))
	gittest.Git(t, checkout, "branch", "deadbee")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "Story")
	address := "https://example.com/acme/repo/commit/" + full
	before := files(t)
	for _, name := range []string{full[:7], full[:12], full} {
		for field, text := range map[string]string{"result": "Commits " + name + ", and the rest.", "decisions": "- One (`" + name + "`)."} {
			_, err := changeFields(workspace, t, "1", map[string]any{field: text})
			checkRefused(t, field+" with a commit", err, "the commit "+name+" has no link; put this in its place: ["+name+"]("+address+")")
		}
	}
	_, done := conclude(workspace, t, core.StatusChange{Number: "1", Decisions: "none", Result: "In " + full[:7] + " and " + address})
	checkRefused(t, "done with a commit", done, "["+full[:7]+"]("+address+")")
	checkSameFiles(t, before)

	for _, text := range []string{
		"[" + full[:7] + "](" + address + ")", address, "<" + address + ">", "0123456789abcdef is of no commit here, nor is 1234567", "the branch deadbee", full[:6],
	} {
		if _, err := changeFields(workspace, t, "1", map[string]any{"result": text}); err != nil {
			t.Errorf("ChangeItem() with the result %q error = %v, want it written", text, err)
		}
	}
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@example.com:acme/repo.git")
	if _, err := changeFields(workspace, t, "1", map[string]any{"result": "In " + full[:7]}); err != nil {
		t.Errorf("ChangeItem() with no web address error = %v, want it written", err)
	}
}

func TestTheCodeOnGitHubIsLinkedByItsFullCommitInEveryForm(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	workspace := openWorkspace(t, gittest.NewCheckout(t, "git@github.com:acme/repo.git"))
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	createStory(t, workspace, "1", "Story")
	for _, link := range []string{"https://github.com/acme/repo/raw/main/a", "https://raw.githubusercontent.com/acme/repo/main/a"} {
		_, err := changeFields(workspace, t, "1", map[string]any{"result": link})
		checkRefused(t, link, err, `goes to "main"`)
		if _, err := changeFields(workspace, t, "1", map[string]any{"result": strings.Replace(link, "main", fullSHA, 1)}); err != nil {
			t.Errorf("ChangeItem() with the full commit error = %v", err)
		}
	}
}
