package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type answered struct {
	Number int
	Title  string
	Remote *core.Remote
}

func hosts(t *testing.T) (session *mcp.ClientSession, remote, folder string, on func(name string)) {
	t.Helper()
	gittest.IsolateFromTheUser(t)
	remote = filepath.Join(t.TempDir(), "records.git")
	gittest.Git(t, "", "init", "--quiet", "--bare", remote)
	session = connect(t, gittest.NewCheckout(t, origin))
	folder = t.TempDir()
	on = func(name string) {
		gittest.UseHome(t, filepath.Join(folder, name))
		t.Setenv("XP_HOST", name)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(folder, name, "config"))
		if err := os.MkdirAll(filepath.Join(folder, name, "config/xp"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name, "config/xp/config.toml"), fmt.Appendf(nil, "[organizations.acme]\nremote = %q\n%s", remote, gittest.Programs(t)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return session, remote, folder, on
}

func TestWhatWaitsAndWhatTookAnotherNumberComesWithTheAnswerAndSyncSolvesAConflict(t *testing.T) {
	session, remote, _, on := hosts(t)
	story := func(title string) (out answered) {
		callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": title, "acceptance_criteria": "- [x] It works."}, &out)
		return out
	}
	edit := func(title string) (out answered) {
		var read core.Item
		callTool(t, session, "read_item", map[string]any{"number": 1}, &read)
		callTool(t, session, "change_item", map[string]any{"number": 1, "version": read.Version, "title": title}, &out)
		return out
	}
	on("here")
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	if out := story("one"); out.Remote != nil {
		t.Errorf("with all sent the answer has remote = %+v, want none", out.Remote)
	}
	on("there")
	callTool(t, session, "read_backlog", map[string]any{}, &struct{}{})
	back := gittest.TakeAway(t, remote)
	on("here")
	story("from here")
	on("there")
	if out := story("from there"); out.Remote == nil || out.Remote.Waiting != 1 || !strings.HasPrefix(out.Remote.Notices[0], "1 commit waits here to go to the remote: ") {
		t.Errorf("offline the answer is %+v, want what waits and why", out)
	}
	if refused := callToolError(t, session, "read_item", map[string]any{"number": 9}); !strings.Contains(refused, "\n1 commit waits here") {
		t.Errorf("a refusal offline = %q, want also what waits", refused)
	}
	if refused := callToolError(t, session, "sync_records", map[string]any{}); !strings.Contains(refused, "1 commit waits here") {
		t.Errorf("sync_records offline = %q, want why", refused)
	}
	back()
	on("here")
	callTool(t, session, "sync_records", map[string]any{}, &struct{}{})
	on("there")
	var backlog answered
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)
	if r := backlog.Remote; r == nil || len(r.Renumbered) != 1 || r.Renumbered[0].From != 2 || r.Renumbered[0].To != 3 || r.Renumbered[0].Created.SHA == "" ||
		!strings.HasPrefix(r.Notices[0], "your story 2 is now 3, because another host created 2") {
		t.Errorf("the answer after the join has remote = %+v, want the new number and its commits", r)
	}

	on("here")
	callTool(t, session, "sync_records", map[string]any{}, &struct{}{})
	on("there")
	callTool(t, session, "sync_records", map[string]any{}, &struct{}{})
	back = gittest.TakeAway(t, remote)
	on("here")
	edit("here")
	on("there")
	edit("there")
	back()
	on("here")
	callTool(t, session, "sync_records", map[string]any{}, &struct{}{})
	on("there")
	var synced core.Synced
	callTool(t, session, "sync_records", map[string]any{}, &synced)
	if len(synced.Conflicts) != 1 || !strings.HasSuffix(synced.Conflicts[0], "S001.md") {
		t.Fatalf("sync_records with a conflict = %+v, want the file to correct", synced)
	}
	if refused := callToolError(t, session, "sync_records", map[string]any{}); !strings.Contains(refused, "still has the marks of the conflict") {
		t.Errorf("sync_records with marks left = %q", refused)
	}
	content, err := os.ReadFile(synced.Conflicts[0])
	if err != nil {
		t.Fatal(err)
	}
	solved := strings.Replace(strings.Replace(string(content), "<<<<<<< this host\n# there\n=======\n", "", 1), ">>>>>>> another host\n", "", 1)
	if err := os.WriteFile(synced.Conflicts[0], []byte(solved), 0o600); err != nil {
		t.Fatal(err)
	}
	callTool(t, session, "sync_records", map[string]any{}, &synced)
	var one answered
	if callTool(t, session, "read_item", map[string]any{"number": 1}, &one); one.Title != "here" || one.Remote != nil {
		t.Errorf("read_item after the merge = %+v, want the title of the other host", one)
	}
}

// The version is the one that the assistant read: what another host sent since then stays too.
func TestAChangeOfTheTextKeepsWhatAnotherHostSentSinceItWasRead(t *testing.T) {
	session, _, folder, on := hosts(t)
	on("here")
	callTool(t, session, "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	callTool(t, session, "create_iteration", map[string]any{"title": "First"}, &struct{}{})
	callTool(t, session, "create_story", map[string]any{"iteration": 1, "title": "one", "acceptance_criteria": "- [x] It works."}, &struct{}{})
	var text, kept core.Text
	callTool(t, session, "read_text", map[string]any{"number": 1}, &text)
	on("there")
	callTool(t, session, "change_text", map[string]any{"number": 1, "append": true, "text": "\n## Notes\n\nFrom there.\n"}, &struct{}{})
	on("here")
	if err := os.Remove(filepath.Join(folder, "here", ".local/share/xp/acme/.git/xp-exchange")); err != nil {
		t.Fatal(err)
	}

	callTool(t, session, "change_text", map[string]any{"number": 1, "version": text.Version, "text": strings.Replace(text.Text, "It works.", "It works here.", 1)}, &struct{}{})

	if callTool(t, session, "read_text", map[string]any{"number": 1}, &kept); !strings.Contains(kept.Text, "It works here.") || !strings.Contains(kept.Text, "From there.") {
		t.Errorf("after both changed it the text is %q, want what each wrote", kept.Text)
	}
}

func TestTheCreationOfAProjectWhoseExchangeBringsAnotherBacklogSaysItOnce(t *testing.T) {
	_, remote, _, on := hosts(t)
	checkout := gittest.NewCheckout(t, origin)
	on("there")
	callTool(t, connect(t, checkout), "create_project", map[string]any{"label": "feature-a"}, &struct{}{})
	gittest.Git(t, checkout, "remote", "set-url", "origin", "git@work-alias:acme/sample.git")
	on("here")
	session := connect(t, checkout)
	gittest.AwayUntilTheNextCommit(t, remote)

	var created, backlog answered
	callTool(t, session, "create_project", map[string]any{"label": "feature-b"}, &created)
	callTool(t, session, "read_backlog", map[string]any{}, &backlog)

	const says = `belongs to example.com/acme/sample, and the origin of this repository is work-alias/acme/sample, where xp created "feature-b"`
	if r := created.Remote; r == nil || len(r.Notices) != 1 || !strings.Contains(r.Notices[0], says) {
		t.Errorf("create_project answered remote = %+v, want a notice with %q", r, says)
	}
	if backlog.Remote != nil {
		t.Errorf("read_backlog answered remote = %+v, want nothing told again", backlog.Remote)
	}
	const restart = "After a change of origin, restart the assistant that is open, because its server keeps the origin that it found."
	if r := created.Remote; r != nil && !strings.Contains(r.Notices[0], restart) {
		t.Errorf("create_project answered remote = %+v, want a notice with %q", r, restart)
	}
	gittest.Git(t, checkout, "remote", "set-url", "origin", origin)
	clearDefaults(t)
	for of, read := range map[string]struct {
		session *mcp.ClientSession
		want    string
	}{"the server that is open": {session, "feature-b"}, "the one of an assistant that was restarted": {connect(t, checkout), "feature-a"}} {
		var backlog core.Backlog
		if callTool(t, read.session, "read_backlog", map[string]any{}, &backlog); backlog.Project != read.want {
			t.Errorf("after the change of origin, read_backlog of %s = %q, want %q", of, backlog.Project, read.want)
		}
	}
}
