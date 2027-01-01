package core_test

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// fileAfter pastes a command in a terminal and answers a file of the place where it ends.
func fileAfter(t *testing.T, dir, command, file string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		// What xp answers there is for PowerShell, and each of them opens the same place.
		found := fileAfterInPowerShell(t, dir, command, file)
		for name, each := range found {
			if each != found["powershell"] {
				t.Errorf("in %s, %s opens %q, and in powershell %q", name, command, each, found["powershell"])
			}
		}
		return found["powershell"]
	}
	cmd := exec.Command("sh", "-c", command+"\ncat "+file)
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return string(output)
}

// fileAfterInPowerShell pastes a command in each PowerShell of the machine, and answers a file of the place where it
// ends in each.
func fileAfterInPowerShell(t *testing.T, dir, command, file string) map[string]string {
	t.Helper()
	shells := standin.PowerShells()
	if len(shells) == 0 {
		t.Skip("the test pastes in PowerShell the command that xp answers, and this machine has none")
	}
	found := map[string]string{}
	for name, paste := range shells {
		cmd := paste(t.Context(), command+"\nGet-Content -Raw "+shell.Word(file))
		cmd.Dir = dir
		var errorOutput strings.Builder
		cmd.Stderr = &errorOutput
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("in %s, %s: %v\n%s%s", name, command, err, output, errorOutput.String())
		}
		// PowerShell ends with a line what it prints.
		found[name] = strings.TrimSuffix(strings.ReplaceAll(string(output), "\r\n", "\n"), "\n")
	}
	return found
}

func TestOnWindowsTheCodeOfASpikeOpensInPowerShellBesideTheReportAndInACommit(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	configure(t, "folder = \"~/ana's records\"\n"+gittest.Programs(t))
	checkout := gittest.NewCheckout(t, origin)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	if _, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "spikes", Storage: "repository", Path: "lab of spikes/", Version: readSettings(t, workspace).Version}); err != nil {
		t.Fatal(err)
	}
	commit := commitInABranch(t, checkout, "spike/probe", "lab of spikes/K002/main.go", "package probe\n")
	createSpike(t, workspace, "1", "Beside")
	createSpike(t, workspace, "1", "In a commit")
	folder := filepath.Join(home, "ana's records/acme/projects/sample/spikes/K001")
	gittest.WriteFile(t, filepath.Join(folder, "probe/main.go"), "package probe\n")
	t.Cleanup(system.Pretend(true))

	beside := readItem(t, workspace, "1").Code
	concluded := changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done", Findings: "It does.", Code: "spike/probe@" + commit}).Code

	if want := `cd "` + folder + `"`; beside == nil || beside.Open != want {
		t.Errorf("the code beside the report = %+v, want it opened with %s", beside, want)
	}
	want := "$d = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()); git worktree add --detach $d " + commit +
		`; if ($?) { cd (Join-Path $d "lab of spikes/K002") }`
	if concluded == nil || concluded.Open != want {
		t.Fatalf("the code in a commit = %+v, want it opened with %s", concluded, want)
	}
	for name, found := range fileAfterInPowerShell(t, home, beside.Open, "probe/main.go") {
		if found != "package probe\n" {
			t.Errorf("in %s, %s opens %q, want the code", name, beside.Open, found)
		}
	}
	inside := filepath.Join(checkout, "docs")
	gittest.WriteFile(t, filepath.Join(inside, "notes.md"), "")
	for name, found := range fileAfterInPowerShell(t, inside, concluded.Open, "main.go") {
		if !strings.HasSuffix(found, "package probe\n") {
			t.Errorf("in %s, %s opens %q, want the code", name, concluded.Open, found)
		}
	}
}

func TestTheCodeBesideTheReportOfASpikeIsAnsweredWithHowToOpenItAndIsNoChangeOfTheSpike(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	configure(t, "folder = \"~/ana's records\"\n"+gittest.Programs(t))
	workspace := openWorkspace(t, gittest.NewCheckout(t, origin))
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	before := createSpike(t, workspace, "1", "Spike")
	folder := filepath.Join(home, "ana's records/acme/projects/sample/spikes/K001")
	gittest.WriteFile(t, filepath.Join(folder, "probe/main.go"), "package probe\n")

	read := readItem(t, workspace, "1")

	if before.Code != nil || read.Code == nil || read.Version != before.Version {
		t.Fatalf("the spike was %+v and is %+v, want code only now, and the same version", before, read)
	}
	if code := *read.Code; code != (core.SpikeCode{Folder: folder, Open: code.Open}) {
		t.Errorf("the code = %+v, want it in %s, with no branch", code, folder)
	}
	if found := fileAfter(t, home, read.Code.Open, "probe/main.go"); found != "package probe\n" {
		t.Errorf("%s opens %q, want the code", read.Code.Open, found)
	}
}

// commitInABranch leaves another branch checked out, where the file is not.
func commitInABranch(t *testing.T, checkout, branch, file, content string) (commit string) {
	t.Helper()
	gittest.Git(t, checkout, "switch", "--quiet", "--create", branch)
	gittest.WriteFile(t, filepath.Join(checkout, file), content)
	gittest.Git(t, checkout, "add", "--all")
	gittest.Git(t, checkout, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "spike")
	commit = strings.TrimSpace(gittest.Git(t, checkout, "rev-parse", "--short", "HEAD"))
	gittest.Git(t, checkout, "switch", "--quiet", "-")
	return commit
}

func TestTheCodeInABranchIsKeptWithItsCommitAndOpensWhileAnotherIsCheckedOut(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	checkout := gittest.NewCheckout(t, origin)
	workspace := openWorkspace(t, checkout)
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	if _, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "spikes", Storage: "repository", Path: "lab of spikes/", Version: readSettings(t, workspace).Version}); err != nil {
		t.Fatal(err)
	}
	commit := commitInABranch(t, checkout, "spike/probe", "lab of spikes/K001/main.go", "package probe\n")
	createSpike(t, workspace, "1", "Spike")

	concluded := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done", Findings: "It does.", Code: "spike/probe@" + commit})

	if concluded.Code == nil {
		t.Fatalf("concluded = %+v, want it with its code", concluded)
	}
	want := core.SpikeCode{Folder: "lab of spikes/K001", Branch: "spike/probe", Commit: commit, Open: concluded.Code.Open}
	if *concluded.Code != want {
		t.Errorf("the code = %+v, want %+v", *concluded.Code, want)
	}
	inside := filepath.Join(checkout, "docs")
	gittest.WriteFile(t, filepath.Join(inside, "notes.md"), "")
	for _, dir := range []string{checkout, inside, inside} {
		if found := fileAfter(t, dir, want.Open, "main.go"); !strings.HasSuffix(found, "\npackage probe\n") {
			t.Errorf("%s opens %q, want the code", want.Open, found)
		}
	}
	if content := files(t)["projects/sample/spikes/K001/README.md"]; !strings.Contains(content, "\ncode: spike/probe@"+commit+":lab of spikes/K001\n") {
		t.Errorf("the record is %s, want the branch, the commit and the folder in it", content)
	}
}

func TestTheCodeOfAnOpenSpikeIsChangedAndTakenAwayAndACommitThatIsNotHereIsKeptAsGiven(t *testing.T) {
	workspace := newProject(t)
	createSpike(t, workspace, "1", "Spike")
	change := func(code string) core.Item {
		t.Helper()
		item, err := workspace.ChangeItem(core.ItemChange{Number: "1", Version: readItem(t, workspace, "1").Version, Fields: map[string]any{"code": code}})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}

	given := change("spike/probe@1a2b3c4")
	elsewhere := change("spike/probe@1a2b3c4:old/place")
	none := change("")

	if given.Code == nil || *given.Code != (core.SpikeCode{Branch: "spike/probe", Commit: "1a2b3c4", Open: given.Code.Open}) {
		t.Errorf("the code = %+v, want it with no folder while the setting names none", given.Code)
	}
	if elsewhere.Code == nil || elsewhere.Code.Folder != "old/place" || elsewhere.Version == given.Version {
		t.Errorf("the spike = %+v, want the folder that was given and another version", elsewhere)
	}
	if none.Code != nil {
		t.Errorf("the code = %+v, want none", none.Code)
	}
}

func TestTheFolderOfTheSettingIsAddedInTheFileTooAndNeverInPlaceOfTheOneGiven(t *testing.T) {
	workspace := newProject(t)
	if _, err := workspace.ChangeSettings(core.SettingsChange{Artifact: "spikes", Storage: "repository", Path: "spikes/", Version: readSettings(t, workspace).Version}); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"", ":spikes/K009"} {
		spike := createSpike(t, workspace, "1", "Spike")
		number := fmt.Sprint(spike.Number)
		want := cmp.Or(strings.TrimPrefix(folder, ":"), "spikes/K00"+number)
		read := readFile(t, workspace, number)

		saved, err := workspace.ChangeItemFile(core.FileChange{
			Number: number, Read: read.Content, Content: edited(t, read.Content, "time_box: 2h\n", "time_box: 2h\ncode: spike/probe@1a2b3c4"+folder+"\n"),
		})
		concluded := changeStatus(t, workspace, core.StatusChange{Number: number, Status: "done", Findings: "a", Code: "spike/probe@5d6e7f8" + folder})

		if err != nil || saved.Code == nil || saved.Code.Folder != want {
			t.Errorf("ChangeItemFile() with the code in %q = %+v, %v, want it in %s", folder, saved.Code, err, want)
		}
		if concluded.Code.Folder != want {
			t.Errorf("the spike concluded with the code in %q has it in %s, want %s", folder, concluded.Code.Folder, want)
		}
	}
}

func TestCodeInAGitRepositoryOfItsOwnIsPointedToAndIsCommittedOnceThatIsGone(t *testing.T) {
	for _, inside := range []string{"", "probe"} {
		workspace := newProject(t)
		createSpike(t, workspace, "1", "Spike")
		createStory(t, workspace, "1", "Other")
		repository := pathOf("sample/spikes/K001/" + inside)
		gittest.Git(t, "", "init", "--quiet", repository)
		gittest.WriteFile(t, filepath.Join(repository, "main.go"), "package probe\n")

		changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
		pointed := changeStatus(t, workspace, core.StatusChange{Number: "1", Status: "done", Findings: "It does."})

		// The folder is named inside the record as git names it.
		says := path.Join(inside, ".git") + " makes a git repository of its own"
		if len(pointed.Problems) != 1 || !strings.Contains(pointed.Problems[0], says) || !reflect.DeepEqual(readBacklog(t, workspace).Problems, pointed.Problems) {
			t.Errorf("the spike has the problems %q, want one with %q, and the backlog the same", pointed.Problems, says)
		}
		if err := os.RemoveAll(filepath.Join(repository, ".git")); err != nil {
			t.Fatal(err)
		}
		createStory(t, workspace, "1", "Next")
		if problems := readItem(t, workspace, "1").Problems; len(problems) != 0 {
			t.Errorf("the spike has the problems %q, want none", problems)
		}
		if committed := lastFiles(t); !strings.Contains(committed, path.Join("K001", inside, "main.go")) {
			t.Errorf("the commits have %s, want the code", committed)
		}
	}
}

func lastFiles(t *testing.T) string {
	t.Helper()
	return gittest.Git(t, repository(), "ls-tree", "-r", "--name-only", "HEAD")
}
