package workflow_test

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestXPReadsWithNoProblemWhatThePassageWrites(t *testing.T) {
	const (
		dates    = "created_at: 2026-12-01T10:00:00.000Z\nupdated_at: 2026-12-02T10:00:00.000Z\n"
		closed   = "closed_at: 2026-12-03T10:00:00.000Z\n"
		criteria = "\n## Acceptance criteria\n\n- [x] It works.\n"
		outcome  = "\n## Decisions\n\nnone\n\n## Result\n\nIt works.\n"
		shop     = "---\nrepository: git.example.com/acme/shop\n---\n"
	)
	before := recordsWith(t, map[string]string{
		"xp-model":                            "5\nxp 0.25.0\n",
		"acme/shop/website/project.md":        shop,
		"acme/shop/website/it01/iteration.md": "---\ntitle: The first\nstatus: closed\nending: ended\nreason: One is not needed.\n" + dates + closed + "---\n",
		"acme/shop/website/it01/S001.md":      "---\ntitle: |-\n  Sign up,\n  and out\nstatus: done\n" + dates + closed + "---\n" + criteria + outcome,
		"acme/shop/website/it01/S002.md":      "---\ntitle: Pay\nstatus: discarded\ndiscard_reason: Not needed.\n" + dates + closed + "---\n" + criteria,
		"acme/shop/website/it02/iteration.md": "---\ntitle: '2026'\nstatus: open\n" + dates + "---\n",
		"acme/shop/website/it02/K003/README.md": "---\ntitle: Which mail?\nstatus: in_progress\ntime_box: 2h\nstarted_at: 2026-12-02T10:00:00.000Z\nstarted_on: laptop\n" + dates +
			"---\n\n## Uncertainties\n\nDoes it send? See [the story](../../it01/S001.md).\n",
		"acme/shop/website/it02/K003/probe.py": "print(1)\n",
		"acme/shop/website/it02/B004.md":       "---\ntitle: It fails\nstatus: pending\ndepends_on: [3]\n" + dates + "---\n\n## Evidence\n\nIt does.\n",
		"acme/shop/website/backlog/S005.md":    "---\ntitle: Later\nstatus: pending\n" + dates + "---\n",
		"acme/shop/website/backlog/S006.md":    "---\ntitle: Gone\nstatus: deleted\nstatus_before_deletion: pending\ndeleted_at: 2026-12-04T10:00:00.000Z\n" + dates + "---\n",
		"acme/shop/stock/project.md":           shop,
		"acme/shop/stock/backlog/S001.md":      "---\ntitle: Count\nstatus: pending\n" + dates + "---\n",
		"beta/rain/rain/project.md":            "---\nrepository: git.example.com/beta/rain\n---\n",
		"beta/rain/rain/it01/iteration.md":     "---\ntitle: Rain\nstatus: open\n" + dates + "---\n",
		"beta/rain/rain/it01/S001.md":          "---\ntitle: It rains\nstatus: pending\n" + dates + "---\n" + criteria,
	}, nil)
	after := filepath.Join(t.TempDir(), "after")
	if said, err := nu(t, "passage.nu", before, after); err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	home := gittest.IsolateFromTheUser(t)
	for file, text := range textsIn(t, after) {
		gittest.WriteFile(t, filepath.Join(home, ".local/share/xp", filepath.FromSlash(file)), text)
	}

	for organization, projects := range map[string]map[string]map[string]int{
		"acme": {
			"website": {"done": 1, "discarded": 1, "in_progress": 1, "pending": 2, "deleted": 1},
			"stock":   {"pending": 1},
		},
		"beta": {"rain": {"pending": 1}},
	} {
		records := filepath.Join(home, ".local/share/xp", organization)
		gittest.Git(t, records, "init", "--quiet")
		gittest.Git(t, records, "add", ".")
		gittest.Git(t, records, "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "the passage")
		workspace, err := core.OpenWorkspace(t.TempDir(), organization)
		if err != nil {
			t.Fatal(err)
		}
		listed, err := workspace.ReadProjects()
		if err != nil || len(listed.Projects) != len(projects) {
			t.Errorf("the projects of %s are %+v (%v), want %v", organization, listed.Projects, err, slices.Sorted(maps.Keys(projects)))
		}
		for label, want := range projects {
			if check, err := workspace.Check(label); err != nil || len(check.Problems) > 0 {
				t.Errorf("the problems of %s are %q (%v), want none", label, check.Problems, err)
			}
			read, err := workspace.ReadItems(core.ItemFilter{Project: label})
			if err != nil {
				t.Fatal(err)
			}
			deleted, err := workspace.ReadDeletedItems(label, "")
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]int{}
			for _, item := range read.Items {
				got[item.Status]++
			}
			if len(deleted.Items) > 0 {
				got["deleted"] = len(deleted.Items)
			}
			if !maps.Equal(got, want) {
				t.Errorf("the items of %s by status are %v, want %v", label, got, want)
			}
		}
	}
	workspace, err := core.OpenWorkspace(gittest.NewCheckout(t, "https://git.example.com/beta/rain.git"), "")
	if err != nil {
		t.Fatal(err)
	}
	if created, err := workspace.CreateStory(core.NewItem{Title: "Snow"}); err != nil || created.Number != 2 {
		t.Errorf("CreateStory() = %+v (%v), want story 2", created, err)
	}
}
