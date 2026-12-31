package records_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheRepositoriesOfAnItemAreReadAndStayThroughAWrite(t *testing.T) {
	const written = "repositories:\n  - git.example.com/acme/shop # the page\n  - git.example.com/acme/team/API\n"
	tree := sampleTree()
	tree[storyPath].Data = []byte(storyWith(written))

	item := itemOf(t, readWithoutProblems(t, tree), 66)

	if want := []string{"git.example.com/acme/shop", "git.example.com/acme/team/API"}; !slices.Equal(item.Repositories, want) {
		t.Errorf("repositories = %q, want %q", item.Repositories, want)
	}
	if changed := change(t, storyPath, storyWith(written), records.SetTitle("b"), records.SetField("status", "pending"), records.SetIteration(0)); !strings.Contains(changed, written) {
		t.Errorf("the changed file =\n%s\nwant the same repositories", changed)
	}
}

func TestARepositoryWithoutItsHostIsAProblem(t *testing.T) {
	for written, says := range map[string]string{
		"repositories: [acme/shop]\n":                   `"acme/shop" in the field "repositories" is not a repository`,
		"repositories: git.example.com/acme/shop\n":     `the field "repositories" needs a list`,
		"repositories: ['git.example.com/acme/a b']\n":  "is not a repository",
		"repositories: [[git.example.com/acme/shop]]\n": "is not a repository",
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(storyWith(written))
		checkProblems(t, read(t, tree), []expected{{storyPath, 4, says}})
	}
}

func TestATitleInAFieldIsAProblemAndIsNotRead(t *testing.T) {
	tree := sampleTree()
	tree[storyPath].Data = []byte("---\ntitle: a\nstatus: pending\niteration: 6\n---\n\n## Acceptance criteria\n\nOne\n")

	project := read(t, tree)

	checkProblems(t, project, []expected{{storyPath, 2, `a story has no field "title"`}, {storyPath, 0, "the story has no title"}})
	if title := itemOf(t, project, 66).Title; title != "" {
		t.Errorf("title = %q, want none", title)
	}
}
