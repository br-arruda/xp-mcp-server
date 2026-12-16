package core_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

// fileAfter pastes a command in a terminal and answers a file of the place where it ends.
func fileAfter(t *testing.T, dir, command, file string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", command+"\ncat "+file)
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return string(output)
}

func TestTheCodeBesideTheReportOfASpikeIsAnsweredWithHowToOpenItAndIsNoChangeOfTheSpike(t *testing.T) {
	home := gittest.IsolateFromTheUser(t)
	configure(t, "folder = \"~/ana's records\"\n"+gittest.Programs(t))
	workspace := openWorkspace(t, gittest.NewCheckout(t, origin))
	createProject(t, workspace, "sample")
	createIteration(t, workspace, "First")
	before := createSpike(t, workspace, "1", "Spike")
	folder := filepath.Join(home, "ana's records/acme/repo/sample/it01/K001")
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
