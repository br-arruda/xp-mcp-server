package core_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const (
	writerCheckout = "XP_TEST_WRITER_CHECKOUT"
	writerStartAt  = "XP_TEST_WRITER_START_AT"
	writerRounds   = "XP_TEST_WRITER_ROUNDS"
	starterLabel   = "XP_TEST_STARTER_LABEL"
	starterVersion = "XP_TEST_STARTER_VERSION"
	editorVersion  = "XP_TEST_EDITOR_VERSION"
	changerVersion = "XP_TEST_CHANGER_VERSION"
	textVersion    = "XP_TEST_TEXT_VERSION"
	processIndex   = "XP_TEST_PROCESS_INDEX"
)

func TestTwoProcessesCreatingTheSameProjectAtOnceBothSucceed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")

	runTwoWritersAtOnce(t, checkout, 1)

	assertOneProjectRecord(t, home)
}

func TestTwoProcessesWritingToAnExistingProjectAtOnceBothSucceed(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	if _, err := openWorkspace(t, checkout).CreateProject("feature-a"); err != nil {
		t.Fatal(err)
	}

	runTwoWritersAtOnce(t, checkout, 50)

	assertOneProjectRecord(t, home)
}

func runTwoWritersAtOnce(t *testing.T, checkout string, rounds int) {
	t.Helper()
	runTwoProcessesAtOnce(t, "TestWriterProcess", checkout, writerRounds+"="+strconv.Itoa(rounds))
}

func runTwoProcessesAtOnce(t *testing.T, body, checkout string, env ...string) []string {
	t.Helper()
	startAt := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixNano(), 10)
	processes := make([]*exec.Cmd, 2)
	outputs := make([]strings.Builder, len(processes))
	for i := range processes {
		processes[i] = exec.Command(os.Args[0], "-test.run=^"+body+"$")
		processes[i].Stdout = &outputs[i]
		processes[i].Stderr = os.Stderr
		processes[i].Env = append(append(os.Environ(),
			writerCheckout+"="+checkout,
			writerStartAt+"="+startAt,
			processIndex+"="+strconv.Itoa(i)), env...)
		if err := processes[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	printed := make([]string, len(processes))
	for i, process := range processes {
		if err := process.Wait(); err != nil {
			t.Errorf("process %d: %v", i, err)
		}
		printed[i] = outputs[i].String()
	}
	return printed
}

func assertOneProjectRecord(t *testing.T, home string) {
	t.Helper()
	database := databaseOf(home, "feature-a")
	if projects := projectRecords(t, database); len(projects) != 1 {
		t.Errorf("project records = %+v, want exactly one", projects)
	}
	entries, err := os.ReadDir(filepath.Dir(database))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), filepath.Base(database)) {
			t.Errorf("unexpected file left in the project folder: %s", entry.Name())
		}
	}
}

func TestTwoProcessesStartingTheSameStoryAtOnceOnlyOneSucceeds(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Wanted by both", Document: criteria()})

	assertOnlyOneStarts(t, checkout, read)
}

func TestTwoProcessesStartingTheSameSpikeAtOnceOnlyOneSucceeds(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	read := createSpike(t, workspace, core.NewItem{Iteration: "1", Label: "S1", Title: "Wanted by both", Document: timeBoxed()})

	assertOnlyOneStarts(t, checkout, read)
}

func assertOnlyOneStarts(t *testing.T, checkout string, read core.Item) {
	t.Helper()
	itemType, label := read.Type, read.Label
	printed := runTwoProcessesAtOnce(t, "TestStarterProcess", checkout, starterLabel+"="+label, starterVersion+"="+read.Version)

	var started, refused int
	for _, output := range printed {
		switch {
		case strings.Contains(output, startedOutcome):
			started++
		case strings.Contains(output, refusedOutcome) && strings.Contains(output, itemType+` "`+label+`" is already in_progress since`) &&
			strings.Contains(output, ` by "process `):
			refused++
		default:
			t.Errorf("a starter printed %q, want it started or refused because the %s is already in progress by the other", output, itemType)
		}
	}
	if started != 1 || refused != 1 {
		t.Errorf("started %d and refused %d, want exactly one of each", started, refused)
	}
}

const (
	startedOutcome = "outcome: started"
	refusedOutcome = "outcome: refused: "
)

func TestStarterProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a starter")
	_, err := workspace.ChangeItemStatus(core.StatusChange{
		Label: os.Getenv(starterLabel), Version: os.Getenv(starterVersion), Status: "in_progress",
		By: "process " + strconv.Itoa(os.Getpid()),
	})
	if err != nil {
		fmt.Println(refusedOutcome + err.Error())
		return
	}
	fmt.Println(startedOutcome)
}

func openWorkspaceAtStart(t *testing.T, role string) core.Workspace {
	t.Helper()
	checkout := os.Getenv(writerCheckout)
	if checkout == "" {
		t.Skip("runs only as " + role + " process")
	}
	startAt, err := strconv.ParseInt(os.Getenv(writerStartAt), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	workspace := openWorkspace(t, checkout)
	time.Sleep(time.Until(time.Unix(0, startAt)))
	return workspace
}

func TestWriterProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a writer")
	rounds, err := strconv.Atoi(os.Getenv(writerRounds))
	if err != nil {
		t.Fatal(err)
	}
	for round := range rounds {
		if _, err := workspace.CreateProject("feature-a"); err != nil {
			fmt.Fprintf(os.Stderr, "round %d: %v\n", round, err)
			t.FailNow()
		}
	}
}

func TestTwoProcessesEditingTheSameStoryFromTheSameVersionAtOnceOnlyOneSucceedsAndTheOtherGetsItsContent(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	read := createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Wanted by both", Document: criteria()})

	printed := runTwoProcessesAtOnce(t, "TestEditorProcess", checkout, editorVersion+"="+read.Version)

	current := readItem(t, workspace, "1")
	var edited, refused int
	for _, output := range printed {
		switch {
		case strings.Contains(output, editedOutcome+current.Title):
			edited++
		case strings.Contains(output, refusedOutcome+`story "1" changed since version `+read.Version) &&
			strings.Contains(output, `"title":"`+current.Title+`"`) && strings.Contains(output, `"version":"`+current.Version+`"`):
			refused++
		default:
			t.Errorf("an editor printed %q, want it edited the story to %q or refused with that content", output, current.Title)
		}
	}
	if edited != 1 || refused != 1 {
		t.Errorf("edited %d and refused %d, want exactly one of each", edited, refused)
	}
}

const editedOutcome = "outcome: edited to "

func TestEditorProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "an editor")
	title := "Edited by process " + strconv.Itoa(os.Getpid())
	_, err := workspace.ChangeItem(core.ItemChange{Label: "1", Version: os.Getenv(editorVersion), Title: title})
	if err != nil {
		fmt.Println(refusedOutcome + err.Error())
		return
	}
	fmt.Println(editedOutcome + title)
}

func TestTwoProcessesChangingTheStatusOfTheSameStoryFromTheSameVersionAtOnceOnlyOneSucceeds(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Wanted by both", Document: criteria()})
	read := changeStatus(t, workspace, core.StatusChange{Label: "1", Status: "in_progress"})

	printed := runTwoProcessesAtOnce(t, "TestStatusChangerProcess", checkout, changerVersion+"="+read.Version)

	current := readItem(t, workspace, "1")
	// Whoever loses sees what the winner left: a story back to pending answers the stale refusal with
	// its content, a story done answers that it never changes again.
	loserRefusal := map[string]string{
		"pending": `story "1" changed since version ` + read.Version,
		"done":    `story "1" is done since ` + current.ClosedAt,
	}[current.Status]
	var changed, refused int
	for _, output := range printed {
		switch {
		case strings.Contains(output, changedOutcome+current.Status):
			changed++
		case loserRefusal != "" && strings.Contains(output, refusedOutcome+loserRefusal) &&
			(current.Status == "done" || strings.Contains(output, `"version":"`+current.Version+`"`)):
			refused++
		default:
			t.Errorf("a changer printed %q, want it changed the story to %s or refused saying so", output, current.Status)
		}
	}
	if changed != 1 || refused != 1 {
		t.Errorf("changed %d and refused %d, want exactly one of each", changed, refused)
	}
}

const changedOutcome = "outcome: changed to "

func TestStatusChangerProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a status changer")
	index, err := strconv.Atoi(os.Getenv(processIndex))
	if err != nil {
		t.Fatal(err)
	}
	status := []string{"pending", "done"}[index]
	_, err = workspace.ChangeItemStatus(core.StatusChange{Label: "1", Version: os.Getenv(changerVersion), Status: status})
	if err != nil {
		fmt.Println(refusedOutcome + err.Error())
		return
	}
	fmt.Println(changedOutcome + status)
}

func TestTwoProcessesMovingItemsOfTheSameIterationAtOnceLeaveEveryItemOnceInItsOwnPosition(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	labels := []string{"1", "2", "3", "4", "5"}
	for _, label := range labels {
		createStory(t, workspace, core.NewItem{Iteration: "1", Label: label, Title: "Story " + label, Document: criteria()})
	}

	runTwoProcessesAtOnce(t, "TestMoverProcess", checkout)

	order := openLabels(t, workspace)["1"]
	if sorted := slices.Sorted(slices.Values(order)); !slices.Equal(sorted, labels) {
		t.Errorf("backlog of iteration 1 after the moves = %v, want each of %v once", order, labels)
	}
	positions := map[int64]string{}
	for _, story := range storedRecords(t, databaseOf(home, "feature-a"), "story") {
		if other, taken := positions[story.Position]; taken {
			t.Errorf("stories %s and %s share the position %d", other, story.Label, story.Position)
		}
		positions[story.Position] = story.Label
	}
}

func TestMoverProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a mover")
	label := []string{"1", "2"}[slices.Index([]string{"0", "1"}, os.Getenv(processIndex))]
	for round, before := range []string{"3", "", "4", "5", "", "3", "4", "", "5", "3"} {
		read, err := workspace.ReadItem(core.ItemLabels{Label: label})
		if err == nil {
			_, err = workspace.ChangeItemPosition(core.ItemMove{Label: label, Version: read.Version, Before: before})
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "round %d: %v\n", round, err)
			t.FailNow()
		}
	}
}

func TestTwoProcessesClosingAnIterationAndCreatingAStoryInItAtOnceNeverLeaveAClosedIterationWithAPendingItem(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	for _, label := range raced {
		createIteration(t, workspace, core.NewIteration{Label: label, Title: "Iteration " + label})
	}

	printed := runTwoProcessesAtOnce(t, "TestCloserOrCreatorProcess", checkout)

	closer, creator := strings.Split(printed[0], "\n"), strings.Split(printed[1], "\n")
	for i, label := range raced {
		closedFirst := closer[i] == closedOutcome &&
			strings.HasPrefix(creator[i], refusedOutcome+`iteration "`+label+`" is closed since `)
		createdFirst := creator[i] == createdOutcome &&
			strings.HasPrefix(closer[i], refusedOutcome+`iteration "`+label+`" still has open items: story "`+label+`" (pending)`)
		if closedFirst == createdFirst {
			t.Errorf("for iteration %s the closer printed %q and the creator %q, want one of them refused because of the other",
				label, closer[i], creator[i])
		}
	}
	database := databaseOf(home, "feature-a")
	pending := map[int64]bool{}
	for _, story := range storedRecords(t, database, "story") {
		pending[story.Parent] = true
	}
	for _, iteration := range storedRecords(t, database, "iteration") {
		if iteration.Status == "closed" && pending[iteration.ID] {
			t.Errorf("iteration %s closed with a pending story", iteration.Label)
		}
	}
}

var raced = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}

const (
	closedOutcome  = "outcome: closed"
	createdOutcome = "outcome: created"
)

func TestCloserOrCreatorProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a closer or a creator")
	closes := os.Getenv(processIndex) == "0"
	for _, label := range raced {
		var err error
		outcome := closedOutcome
		if closes {
			_, err = workspace.CloseIteration(core.IterationClosing{Label: label})
		} else {
			outcome = createdOutcome
			_, err = workspace.CreateStory(core.NewItem{Iteration: label, Label: label, Title: "Late", Document: criteria()})
		}
		if err != nil {
			outcome = refusedOutcome + err.Error()
		}
		fmt.Println(outcome)
	}
}

func TestTwoProcessesWritingTheSameTextFromTheSameVersionAtOnceLeaveOneWriteAndOneRefusal(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, "https://example.com/acme/sample.git")
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "feature-a")
	createIteration(t, workspace, core.NewIteration{Label: "1", Title: "First"})
	createStory(t, workspace, core.NewItem{Iteration: "1", Label: "1", Title: "Wanted by both", Document: criteria()})
	path := filepath.Join(textsOf(home, "feature-a"), "1", "1.md")
	writeText(t, path, "Read by both.\n")

	printed := runTwoProcessesAtOnce(t, "TestTextWriterProcess", checkout, textVersion+"="+versionOf("Read by both.\n"))

	current := readText(t, workspace, core.ItemLabels{Label: "1"})
	var written, refused int
	for _, output := range printed {
		switch {
		case strings.Contains(output, writtenOutcome+current.Text):
			written++
		case strings.Contains(output, refusedOutcome+`the text of story "1" changed since version `+versionOf("Read by both.\n")) &&
			strings.Contains(output, `"version":"`+current.Version+`"`):
			refused++
		default:
			t.Errorf("a writer printed %q, want it wrote %q or was refused with that text", output, current.Text)
		}
	}
	if written != 1 || refused != 1 {
		t.Errorf("written %d and refused %d, want exactly one of each", written, refused)
	}
	assertFiles(t, filepath.Dir(path), map[string]string{"1.md": current.Text, "1.md.previous": "Read by both.\n"})
}

const writtenOutcome = "outcome: wrote "

func TestTextWriterProcess(t *testing.T) {
	workspace := openWorkspaceAtStart(t, "a text writer")
	text := "Written by process " + strconv.Itoa(os.Getpid())
	_, err := workspace.ChangeText(core.TextChange{Label: "1", Text: text, Version: os.Getenv(textVersion)})
	if err != nil {
		fmt.Println(refusedOutcome + err.Error())
		return
	}
	fmt.Println(writtenOutcome + text)
}
