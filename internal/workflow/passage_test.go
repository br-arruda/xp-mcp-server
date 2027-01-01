package workflow_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

const fence = "```"

// Two projects of one repository, one of another, and one of another organization.
var recordsOfModel5 = map[string]string{
	"xp-model":                       "5\nxp 0.23.0\n",
	".gitignore":                     ".env\n",
	".git/HEAD":                      "ref: refs/heads/main\n",
	"acme/shop/shop/project.md":      "---\nrepository: git.example.com/acme/shop\nlanguage:\n  mode: user\n---\n",
	"acme/shop/shop/docs/project.md": "# The shop\n\nIt started in [the first iteration](../it01/iteration.md).\n",
	"acme/shop/shop/it01/iteration.md": "---\ntitle: The first\nstatus: closed\nending: finished\n---\n## Goal\n\n" +
		"[The story](S001.md), and [what comes](../it02/iteration.md).\n",
	"acme/shop/shop/it01/S001.md": "---\ntitle: \"One line\\nand \\\"another\\\"\"\nstatus: done\norigin: 'Said: \"now\"'\n---\n\n" +
		"# A heading of its own\n\n" +
		"[item](../it02/K003/README.md#findings), [iteration](iteration.md \"the first\"), ![picture](the%20picture.png), " +
		"[document](../docs/project.md), [nowhere](../it09/S099.md), [other](../../stock/it01/B001.md), " +
		"[another](<../../../site/site/backlog/S002.md>), [apart](../../../../umbrella/rain/rain/it01/S001.md), " +
		"[at the root](../../../../.gitignore), [out](../../../../../elsewhere.md), [page](https://example.com/it01/S001.md), [here](#a-heading-of-its-own).\n\n" +
		"`[code](iteration.md)` and <img src=\"the picture.png\">\n\n" +
		fence + "markdown\n[code](iteration.md)\n" + fence + "\n\n[by name]: ../backlog/S004.md\n",
	"acme/shop/shop/it01/the picture.png": "a picture",
	"acme/shop/shop/it02/iteration.md":    "---\ntitle: 2026\nstatus: open\n---\n",
	"acme/shop/shop/it02/K003/README.md": "---\nstatus: in_progress\ntitle: >-\n  It is\n  folded\ntime_box: 2h\n---\n\n" +
		"[code](probe/main.go), [story](../../it01/S001.md)\n",
	"acme/shop/shop/it02/K003/probe/main.go":  "package main\n",
	"acme/shop/shop/it02/K003/probe/notes.md": "---\ntitle: notes\n---\n[report](../README.md), [bug](../../B005.md)\n",
	"acme/shop/shop/it02/K003/probe/.hidden":  "hidden\n",
	"acme/shop/shop/it02/B005.md":             "---\ntitle: A <br> in it\nstatus: deleted\nstatus_before_deletion: done\ndeleted_at: 2026-01-31\n---\n\nText with no line end",
	"acme/shop/shop/backlog/S004.md":          "---\ntitle: Later\nstatus: pending\n---\n",
	"acme/shop/stock/project.md":              "---\nrepository: git.example.com/acme/shop\nstorage:\n  project_document:\n    storage: local\n    path: project.md\n  decisions:\n    storage: local\n    path: decisions/\n  contracts:\n    storage: local\n    path: docs/\n---\n",
	"acme/shop/stock/it01/iteration.md":       "---\ntitle: The stock\nstatus: open\n---\n",
	"acme/shop/stock/it01/B001.md":            "---\ntitle: It is wrong\nstatus: discarded\n---\n",
	"acme/site/site/project.md":               "---\nrepository: git.example.com/acme/site\n---\n",
	"acme/site/site/backlog/S002.md":          "---\nstatus: pending\ntitle: |-\n  A page\n\n  in two parts\n---\n",
	"umbrella/rain/rain/project.md":           "---\nrepository: git.example.com/umbrella/rain\n---\n",
	"umbrella/rain/rain/it01/iteration.md":    "---\ntitle: Rain\nstatus: open\n---\n",
	"umbrella/rain/rain/it01/S001.md":         "---\r\ntitle: It rains\r\nstatus: pending\r\n---\r\nA lot\r\n",
}

var recordsOfModel6 = map[string]string{
	"acme/xp-model":                                 "6\n",
	"acme/.gitignore":                               ".env\n",
	"acme/projects/shop/project.md":                 "---\nrepository: git.example.com/acme/shop\nlanguage:\n  mode: user\n---\n",
	"acme/projects/shop/docs/project.md":            "# The shop\n\nIt started in [the first iteration](../iterations/01.md).\n",
	"acme/projects/shop/iterations/01.md":           "---\nstatus: closed\nending: finished\n---\n# The first\n\n## Goal\n\n[The story](../stories/S001.md), and [what comes](02.md).\n",
	"acme/projects/shop/it01/the picture.png":       "a picture",
	"acme/projects/shop/iterations/02.md":           "---\nstatus: open\n---\n# 2026\n",
	"acme/projects/shop/spikes/K003/probe/main.go":  "package main\n",
	"acme/projects/shop/spikes/K003/probe/.hidden":  "hidden\n",
	"acme/projects/shop/spikes/K003/probe/notes.md": "---\ntitle: notes\n---\n[report](../README.md), [bug](../../../bugs/B005.md)\n",
	"acme/projects/shop/bugs/B005.md":               "---\niteration: 2\nrepositories: [git.example.com/acme/shop]\nstatus: deleted\nstatus_before_deletion: done\ndeleted_at: 2026-01-31\n---\n# A <br> in it\n\nText with no line end",
	"acme/projects/shop/stories/S004.md":            "---\nrepositories: [git.example.com/acme/shop]\nstatus: pending\n---\n# Later\n",
	"acme/projects/stock/project.md":                "---\nstorage:\n  project_document:\n    storage: local\n    path: project.md\n  decisions:\n    storage: local\n    path: decisions/\n  contracts:\n    storage: local\n    path: docs/\n---\n",
	"acme/projects/stock/iterations/01.md":          "---\nstatus: open\n---\n# The stock\n",
	"acme/projects/stock/bugs/B001.md":              "---\niteration: 1\nrepositories: [git.example.com/acme/shop]\nstatus: discarded\n---\n# It is wrong\n",
	"acme/projects/site/project.md":                 "---\nrepository: git.example.com/acme/site\n---\n",
	"acme/projects/site/stories/S002.md":            "---\nstatus: pending\nrepositories: [git.example.com/acme/site]\n---\n# A page<br><br>in two parts\n",
	"umbrella/xp-model":                             "6\n",
	"umbrella/.gitignore":                           ".env\n",
	"umbrella/projects/rain/project.md":             "---\nrepository: git.example.com/umbrella/rain\n---\n",
	"umbrella/projects/rain/iterations/01.md":       "---\nstatus: open\n---\n# Rain\n",
	"umbrella/projects/rain/stories/S001.md":        "---\r\niteration: 1\r\nrepositories: [git.example.com/umbrella/rain]\r\nstatus: pending\r\n---\r\n# It rains\r\n\r\nA lot\r\n",
	"acme/projects/shop/spikes/K003/README.md":      "---\nstatus: in_progress\niteration: 2\nrepositories: [git.example.com/acme/shop]\ntime_box: 2h\n---\n# It is folded\n\n[code](probe/main.go), [story](../../stories/S001.md)\n",
	"acme/projects/shop/stories/S001.md": "---\niteration: 1\nrepositories: [git.example.com/acme/shop]\nstatus: done\norigin: 'Said: \"now\"'\n---\n# One line<br>and \"another\"\n\n" +
		"# A heading of its own\n\n" +
		"[item](../spikes/K003/README.md#findings), [iteration](../iterations/01.md \"the first\"), ![picture](../it01/the%20picture.png), " +
		"[document](../docs/project.md), [nowhere](../it09/S099.md), [other](../../stock/bugs/B001.md), " +
		"[another](<../../site/stories/S002.md>), [apart](../../../../umbrella/projects/rain/stories/S001.md), " +
		"[at the root](../../../.gitignore), [out](../../../../../elsewhere.md), [page](https://example.com/it01/S001.md), [here](#a-heading-of-its-own).\n\n" +
		"`[code](iteration.md)` and <img src=\"../it01/the%20picture.png\">\n\n" +
		fence + "markdown\n[code](iteration.md)\n" + fence + "\n\n[by name]: S004.md\n",
}

func recordsWith(t *testing.T, base map[string]string, changes map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	texts := maps.Clone(base)
	maps.Copy(texts, changes)
	for file, text := range texts {
		if text != missing {
			write(t, filepath.Join(folder, filepath.FromSlash(file)), text)
		}
	}
	return folder
}

const missing = "(missing)"

func nu(t *testing.T, script string, args ...string) (string, error) {
	t.Helper()
	file := filepath.Join("..", "..", "scripts", script)
	// Go answers a test from its cache unless a file that the test itself looked at changed, and only nu opens this one.
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	said, err := exec.Command("nu", append([]string{file}, args...)...).CombinedOutput()
	return string(said), err
}

func textsIn(t *testing.T, folder string) map[string]string {
	t.Helper()
	texts := map[string]string{}
	for _, file := range filesIn(t, folder) {
		content, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		texts[file] = string(content)
	}
	return texts
}

func isEqual(t *testing.T, got, want map[string]string) {
	t.Helper()
	files := maps.Clone(got)
	maps.Copy(files, want)
	for _, file := range slices.Sorted(maps.Keys(files)) {
		is, isThere := got[file]
		wanted, isWanted := want[file]
		if is != wanted || isThere != isWanted {
			t.Errorf("%s is there: %t, wanted: %t, with\n%s\nwant\n%s", file, isThere, isWanted, is, wanted)
		}
	}
}

func TestTheRecordsPassToTheFoldersOfTheirOrganizationAndOfTheirType(t *testing.T) {
	before := recordsWith(t, recordsOfModel5, nil)
	after := filepath.Join(t.TempDir(), "after")

	said, err := nu(t, "passage.nu", before, after)
	if err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}

	isEqual(t, textsIn(t, after), recordsOfModel6)
	isEqual(t, textsIn(t, before), recordsOfModel5)

	said, err = nu(t, "check-passage.nu", before+string(filepath.Separator), after+string(filepath.Separator))
	if err != nil {
		t.Errorf("the check fails: %v:\n%s", err, said)
	}
}

func TestThePassageRefusesWhatItCannotTakeWhole(t *testing.T) {
	for name, test := range map[string]struct {
		changes map[string]string
		says    []string
	}{
		"two projects of one label in an organization": {
			map[string]string{"acme/site/shop/project.md": "---\n---\n"},
			[]string{"acme/shop/shop", "acme/site/shop"},
		},
		"two items of one number": {
			map[string]string{"acme/shop/shop/it02/S001.md": "---\ntitle: Again\nstatus: done\n---\n"},
			[]string{"acme/shop/shop/it01/S001.md", "acme/shop/shop/it02/S001.md"},
		},
		"a file of no project":    {map[string]string{"acme/shop/notes.md": "notes"}, []string{"acme/shop/notes.md"}},
		"a record with no fields": {map[string]string{"acme/shop/shop/it01/S001.md": "text"}, []string{"acme/shop/shop/it01/S001.md"}},
		"a record with no title":  {map[string]string{"acme/shop/shop/it01/S001.md": "---\nstatus: done\n---\n"}, []string{"acme/shop/shop/it01/S001.md"}},
		"another model":           {map[string]string{"xp-model": "6\n"}, []string{"model 5"}},
	} {
		t.Run(name, func(t *testing.T) {
			after := filepath.Join(t.TempDir(), "after")
			said, err := nu(t, "passage.nu", recordsWith(t, recordsOfModel5, test.changes), after)
			if err == nil {
				t.Error("the script passed")
			}
			contains(t, said, test.says...)
			if _, err := os.Stat(after); !os.IsNotExist(err) {
				t.Errorf("the new folder is there: %v", err)
			}
		})
	}
}

func TestThePassageWritesInNoFolderThatExists(t *testing.T) {
	after := t.TempDir()
	said, err := nu(t, "passage.nu", recordsWith(t, recordsOfModel5, nil), after)
	if err == nil {
		t.Error("the script passed")
	}
	contains(t, said, "exists")
	if files := filesIn(t, after); len(files) != 0 {
		t.Errorf("the folder has %q", files)
	}
}

func TestTheCheckOfThePassageCountsTheItemsOfEachProjectByStatus(t *testing.T) {
	said, err := nu(t, "check-passage.nu", recordsWith(t, recordsOfModel5, nil), recordsWith(t, recordsOfModel6, map[string]string{"acme/.git/HEAD": "ref"}))
	if err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	contains(t, said,
		"acme/shop: 2 iterations, 4 items: 1 deleted, 1 done, 1 in_progress, 1 pending\n",
		"acme/site: 0 iterations, 1 items: 1 pending\n",
		"acme/stock: 1 iterations, 1 items: 1 discarded\n",
		"umbrella/rain: 1 iterations, 1 items: 1 pending\n")
}

func TestTheCheckOfThePassageNamesEachFileThatDiffers(t *testing.T) {
	const (
		item = "acme/projects/shop/stories/S001.md"
		page = "acme/projects/site/stories/S002.md"
		rain = "umbrella/projects/rain/stories/S001.md"
	)
	replaced := func(file, old, new string) map[string]string {
		if !strings.Contains(recordsOfModel6[file], old) {
			t.Fatalf("%s has no %q", file, old)
		}
		return map[string]string{file: strings.Replace(recordsOfModel6[file], old, new, 1)}
	}
	for name, test := range map[string]struct {
		changes map[string]string
		file    string
	}{
		"one byte of a text":            {replaced(item, "of its own", "of its oWn"), item},
		"one byte of the end of a text": {replaced("acme/projects/shop/bugs/B005.md", "no line end", "no line end\n"), "acme/projects/shop/bugs/B005.md"},
		"the title":                     {replaced(item, "One line<br>", "One line "), item},
		"a title cut at its first part": {
			map[string]string{page: "---\nrepositories: [git.example.com/acme/site]\nstatus: pending\n\n  in two parts\n---\n# A page\n"}, page,
		},
		"the line end of a field":          {replaced(rain, "iteration: 1\r\n", "iteration: 1\n"), rain},
		"the line end of a title":          {replaced(rain, "# It rains\r\n", "# It rains\n"), rain},
		"the line end below a title":       {replaced(rain, "rains\r\n\r\n", "rains\r\n\n"), rain},
		"the line end of the last ---":     {replaced(rain, "---\r\n#", "---\n#"), rain},
		"another field":                    {replaced(item, "now", "later"), item},
		"a field that is gone":             {replaced("acme/projects/shop/spikes/K003/README.md", "time_box: 2h\n", ""), "acme/projects/shop/spikes/K003/README.md"},
		"the iteration":                    {replaced(item, "iteration: 1", "iteration: 2"), item},
		"an iteration of the backlog":      {replaced("acme/projects/shop/stories/S004.md", "---\n", "---\niteration: 1\n"), "acme/projects/shop/stories/S004.md"},
		"the repository":                   {replaced(item, "acme/shop]", "acme/site]"), item},
		"the settings":                     {replaced("acme/projects/shop/project.md", "user", "repository"), "acme/projects/shop/project.md"},
		"the model":                        {map[string]string{"acme/xp-model": "5\n"}, "acme/xp-model"},
		"a file at the root":               {map[string]string{"umbrella/.gitignore": ""}, "umbrella/.gitignore"},
		"the code of a spike":              {map[string]string{"acme/projects/shop/spikes/K003/probe/main.go": "package moin\n"}, "acme/projects/shop/spikes/K003/probe/main.go"},
		"an item that is missing":          {map[string]string{item: missing}, item},
		"a picture that is missing":        {map[string]string{"acme/projects/shop/it01/the picture.png": missing}, "acme/projects/shop/it01/the picture.png"},
		"a file that was invented":         {map[string]string{"acme/projects/shop/bugs/B009.md": "---\nstatus: done\n---\n# New\n"}, "acme/projects/shop/bugs/B009.md"},
		"a broken link":                    {replaced(item, "(../iterations/01.md", "(iteration.md"), item},
		"a link to another file":           {replaced(item, "(../iterations/01.md", "(../iterations/02.md"), item},
		"a link that loses its heading":    {replaced(item, "README.md#findings", "README.md"), item},
		"a link that led nowhere":          {replaced(item, "../it09/S099.md", "../stories/S099.md"), item},
		"a link of a file beside a report": {replaced("acme/projects/shop/spikes/K003/probe/notes.md", "../../../bugs/B005.md", "../../B005.md"), "acme/projects/shop/spikes/K003/probe/notes.md"},
	} {
		t.Run(name, func(t *testing.T) {
			said, err := nu(t, "check-passage.nu", recordsWith(t, recordsOfModel5, nil), recordsWith(t, recordsOfModel6, test.changes))
			if err == nil {
				t.Error("the check passed")
			}
			contains(t, said, test.file+": ")
			if test.changes[test.file] == missing {
				return
			}
			for file := range recordsOfModel6 {
				if file != test.file && strings.Contains(said, "\n"+file+": ") {
					t.Errorf("it names %s, which is right:\n%s", file, said)
				}
			}
		})
	}
}

// inGit makes a repository of the folder, with all that git does not ignore in its index.
func inGit(t *testing.T, folder string) {
	t.Helper()
	gittest.Git(t, "", "init", "--quiet", folder)
	gittest.Git(t, folder, "add", "--all")
}

func TestTheCheckOfWhatIsStagedNamesWhatGitIgnoredBeforeAndWhatItHadAndLost(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	const spike = "acme/shop/shop/it02/K003/"
	for name, test := range map[string]struct {
		changes map[string]string
		exclude string
		// What is in the new repository, where the records of the old folder went into those of another.
		rules  string
		staged string
	}{
		"the rules of the root go along":       {changes: map[string]string{spike + ".secret": "s", ".gitignore": ".secret\n"}, rules: ".secret\n"},
		"the rules of the root stay behind":    {changes: map[string]string{spike + ".secret": "s", ".gitignore": ".secret\n"}, rules: "", staged: ".secret"},
		"a rule names the folder of before":    {changes: map[string]string{spike + ".secret": "s", ".gitignore": "/" + spike + ".secret\n"}, rules: "/" + spike + ".secret\n", staged: ".secret"},
		"a rule is in the folder of iteration": {changes: map[string]string{spike + ".secret": "s", "acme/shop/shop/it02/.gitignore": ".secret\n"}, staged: ".secret"},
		"a rule is only of the old repository": {changes: map[string]string{spike + ".secret": "s"}, exclude: ".secret\n", staged: ".secret"},
		"a rule goes along in the spike":       {changes: map[string]string{spike + ".secret": "s", spike + ".gitignore": ".secret\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			before := recordsWith(t, recordsOfModel5, map[string]string{".git/HEAD": missing})
			for file, text := range test.changes {
				write(t, filepath.Join(before, filepath.FromSlash(file)), text)
			}
			gittest.Git(t, "", "init", "--quiet", before)
			write(t, filepath.Join(before, ".git", "info", "exclude"), test.exclude)
			gittest.Git(t, before, "add", "--all")
			after := filepath.Join(t.TempDir(), "after")
			if said, err := nu(t, "passage.nu", before, after); err != nil {
				t.Fatalf("%v:\n%s", err, said)
			}
			acme := filepath.Join(after, "acme")
			write(t, filepath.Join(acme, ".gitignore"), test.rules)
			inGit(t, acme)

			said, err := nu(t, "check-passage.nu", "staged", before, acme)

			if (err != nil) != (test.staged != "") {
				t.Errorf("the check says %v:\n%s", err, said)
			}
			if test.staged != "" {
				contains(t, said, "projects/shop/spikes/K003/"+test.staged+": git ignored it")
			}
		})
	}
}

func TestTheCheckOfWhatIsStagedNamesWhatGitHadAndARuleOfTheNewPlaceHides(t *testing.T) {
	gittest.IsolateFromTheUser(t)
	before := recordsWith(t, recordsOfModel5, map[string]string{".git/HEAD": missing})
	inGit(t, before)
	after := filepath.Join(t.TempDir(), "after")
	if said, err := nu(t, "passage.nu", before, after); err != nil {
		t.Fatalf("%v:\n%s", err, said)
	}
	acme := filepath.Join(after, "acme")
	write(t, filepath.Join(acme, ".gitignore"), "main.go\n")
	inGit(t, acme)

	said, err := nu(t, "check-passage.nu", "staged", before, acme)

	if err == nil {
		t.Error("the check passed")
	}
	contains(t, said, "projects/shop/spikes/K003/probe/main.go: git had it")
}
