package core_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// giveTheme writes the field as an earlier xp did.
func giveTheme(t *testing.T, path, theme string) {
	t.Helper()
	replaceByHand(t, path, "\ntitle: ", "\ntheme: "+theme+"\ntitle: ")
}

func commitByHand(t *testing.T) {
	t.Helper()
	gittest.Git(t, repository(), "add", "--all", "acme")
	gittest.Git(t, repository(), "-c", "user.name=me", "-c", "user.email=me@localhost", "commit", "--quiet", "--message", "by an earlier xp")
}

func TestAThemeIsATagOfItsItemAndAChangeOfTheItemWritesItSo(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createStory(t, workspace, "1", "Another")
	giveTheme(t, "sample/it01/S001.md", "Access Control")
	giveTheme(t, "sample/it01/S002.md", "CLI")
	commitByHand(t)

	items, err := workspace.ReadItems(core.ItemFilter{Tags: []string{"access-control"}})
	if err != nil || len(items.Items) != 1 || !reflect.DeepEqual(readItem(t, workspace, "1").Tags, []string{"access-control"}) {
		t.Fatalf("ReadItems() = %+v, %v, want 1 alone, with the tag of its theme", items, err)
	}
	if modelHere(t) != "" {
		t.Error("the records were raised by a reading")
	}
	changed, err := changeFields(workspace, t, "1", map[string]any{"title": "Changed"})

	if content := files(t)[storyFile]; err != nil || !reflect.DeepEqual(changed.Tags, []string{"access-control"}) ||
		!strings.Contains(content, "\ntags: [access-control]\n") || strings.Contains(content, "theme") {
		t.Errorf("ChangeItem() = %+v, %v, and the file\n%s\nwant the theme among the tags", changed, err, content)
	}
	if !strings.HasPrefix(modelHere(t), "3\n") || !lastCommitHas(t, records.ModelFile) {
		t.Errorf("the model = %q, want 3 in the commit of the change", modelHere(t))
	}
	if content := files(t)["acme/repo/sample/it01/S002.md"]; !strings.Contains(content, "\ntheme: CLI\n") {
		t.Errorf("the item that was not changed is\n%s\nwant it as it was", content)
	}
}

func TestTheTagsGivenTakeThePlaceOfTheOneOfTheThemeToo(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	giveTheme(t, "sample/it01/S001.md", "CLI")

	changed, err := changeFields(workspace, t, "1", map[string]any{"tags": []string{"docs"}})

	if err != nil || !reflect.DeepEqual(changed.Tags, []string{"docs"}) {
		t.Errorf("ChangeItem() = %+v, %v, want the tag docs alone", changed, err)
	}
}

func TestTheThemesOfAProjectAreSaidAndThenBecomeTagsInOneCommit(t *testing.T) {
	workspace := newProject(t)
	for range 6 {
		createStory(t, workspace, "1", "Story")
	}
	changeStatus(t, workspace, core.StatusChange{Number: "2", Status: "done"})
	changeStatus(t, workspace, core.StatusChange{Number: "3", Status: "discarded", Reason: "Obsolete"})
	deleteItem(t, workspace, "4")
	for _, file := range []string{"S001", "S002", "S003", "S004"} {
		giveTheme(t, "sample/it01/"+file+".md", "Access Control")
	}
	giveTheme(t, "sample/it01/S005.md", "'?'")
	commitByHand(t)
	was, before := lastCommits(t, "50"), files(t)
	want := []core.Theme{{Name: "Access Control", Tag: "access-control", Items: []int{1, 2, 3, 4}}}

	said, err := workspace.ReadThemes("")

	if err != nil || len(said) != 1 || said[0].Project != "sample" || !reflect.DeepEqual(said[0].Themes, want) ||
		len(said[0].Problems) != 1 || !strings.Contains(said[0].Problems[0], "S005.md") {
		t.Fatalf("ReadThemes() = %+v, %v, want %+v, and what is wrong in 5", said, err, want)
	}
	checkSameFiles(t, before)
	done, err := workspace.ConvertThemes("sample")
	if err != nil || !reflect.DeepEqual(done.Themes, want) {
		t.Fatalf("ConvertThemes() = %+v, %v, want %+v", done, err, want)
	}
	if log := lastCommits(t, "50"); log != "sample: the themes of 4 items became tags\n"+was {
		t.Errorf("the log is\n%s\nwant one commit more than\n%s", log, was)
	}
	if !strings.HasPrefix(modelHere(t), "3\n") {
		t.Errorf("the model = %q, want 3", modelHere(t))
	}
	after := files(t)
	for path, content := range before {
		expected := content
		if slices.ContainsFunc([]string{"S001", "S002", "S003", "S004"}, func(name string) bool { return strings.HasSuffix(path, name+".md") }) {
			expected = strings.Replace(content, "theme: Access Control\n", "", 1)
			expected = strings.Replace(expected, "\n---\n", "\ntags: [access-control]\n---\n", 1)
		}
		if after[path] != expected {
			t.Errorf("%s is\n%s\nwant\n%s", path, after[path], expected)
		}
	}

	// One that an earlier xp wrote before it saw the model.
	giveTheme(t, "sample/it01/S006.md", "CLI")
	if again, err := workspace.ConvertThemes("sample"); err != nil || len(again.Themes) != 1 || !reflect.DeepEqual(readItem(t, workspace, "6").Tags, []string{"cli"}) {
		t.Errorf("ConvertThemes() again = %+v, %v, want the theme that came later as a tag", again, err)
	}
	was = lastCommits(t, "50")
	if _, err := workspace.ConvertThemes("sample"); err != nil || lastCommits(t, "50") != was {
		t.Errorf("ConvertThemes() with no theme: %v, and the log is\n%s\nwant no commit", err, lastCommits(t, "50"))
	}
}

func TestAnItemWithSomethingToCorrectKeepsItsThemeAndHoldsBackNoOther(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createStory(t, workspace, "1", "Another")
	giveTheme(t, "sample/it01/S001.md", "CLI\npoints: 4")
	giveTheme(t, "sample/it01/S002.md", "CLI")
	commitByHand(t)

	done, err := workspace.ConvertThemes("sample")

	if err != nil || len(done.Themes) != 1 || !reflect.DeepEqual(done.Themes[0].Items, []int{2}) || len(done.Problems) != 1 || !strings.Contains(done.Problems[0], "S001.md") {
		t.Errorf("ConvertThemes() = %+v, %v, want 2 alone, and what to correct in 1", done, err)
	}
}

func TestTheThemesOfEveryProjectOfTheRepositoryAreSaid(t *testing.T) {
	workspace := newProject(t)
	createStory(t, workspace, "1", "Story")
	createProject(t, workspace, "website")

	all, err := workspace.ReadThemes("")
	one, oneErr := workspace.ReadThemes("website")
	_, unknown := workspace.ReadThemes("none")

	if err != nil || oneErr != nil || len(all) != 2 || all[0].Project != "sample" || all[1].Project != "website" || len(one) != 1 || one[0].Project != "website" {
		t.Errorf("ReadThemes() = %+v, %v, and of website %+v, %v; want both projects and then one", all, err, one, oneErr)
	}
	checkRefused(t, "ReadThemes()", unknown, `project "none" does not exist`)
}

func TestWhatAnotherHostChangedInAnItemStaysWhenItsThemeBecomesATagHere(t *testing.T) {
	h := newHosts(t)
	here := h.on(t, "here")
	createProject(t, here, "sample")
	createIteration(t, here, "First")
	createStory(t, here, "1", "Story")
	giveTheme(t, "sample/it01/S001.md", "CLI")
	createIteration(t, here, "Second")
	readBacklog(t, h.on(t, "there"))
	back := h.away(t)
	replaceByHand(t, "sample/it01/S001.md", "title: Story", "title: Changed there")
	if _, err := h.on(t, "here").ConvertThemes("sample"); err != nil {
		t.Fatal(err)
	}
	back()
	for _, name := range []string{"here", "there", "here"} {
		if _, err := h.on(t, name).Sync(); err != nil {
			t.Fatal(err)
		}
	}

	item := readItem(t, h.on(t, "here"), "1")

	if content := files(t)[storyFile]; item.Title != "Changed there" || !reflect.DeepEqual(item.Tags, []string{"cli"}) || strings.Contains(content, "theme") {
		t.Errorf("the item is %+v, and its file\n%s\nwant the title of the other host, and the theme as a tag", item, content)
	}
}
