package records_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const storyTop = "---\ntitle: a\nstatus: pending\nposition: 1\n---\n"

func TestChangingASectionKeepsTheOnesAfterACodeFence(t *testing.T) {
	for name, text := range map[string]string{
		"in an item of a list":           "- ```sh\n  go test\n  ```\n- b\n",
		"in a numbered item":             "1. ```\n   ## Findings\n   ```\n",
		"in a quote":                     "> ```\n> a\n",
		"in an item that ends before it": "- ```sh\n  go test\n",
		"longer than the one inside":     "````md\n```\n## Notes\n```\n````\n",
		"with text after an inner mark":  "```md\n``` a\n## Notes\n```\n",
		"of tildes around accents":       "~~~\n``` \n## Notes\n~~~\n",
		"a heading indented as code":     "a\n\n    ## Notes\n",
		"a title underlined":             "One\n---\nTwo\n",
	} {
		t.Run(name, func(t *testing.T) {
			before := storyTop + "## Acceptance criteria\n" + text + "## Notes\nprecious\n"

			got := change(t, storyPath, before, records.SetSection("acceptance_criteria", "- NEW"))
			checkReplaced(t, before, got, "criteria\n"+text, "criteria\n- NEW\n")

			windows := change(t, storyPath, string(withWindowsLineEnds(before)), records.SetSection("acceptance_criteria", "- NEW"))
			if want := string(withWindowsLineEnds(got)); windows != want {
				t.Errorf("with Windows line ends =\n%q\nwant\n%q", windows, want)
			}
		})
	}
}

func TestFindingsAreReadAndWrittenAfterAFenceInAnItemOfAList(t *testing.T) {
	tree := sampleTree()
	const text = "- ```sh\n  go test\n  ```\n- b"
	file, err := read(t, tree).NewSpike(records.NewSpike{Iteration: 6, Title: "a", TimeBox: "2h", Uncertainties: text})
	if err != nil {
		t.Fatalf("NewSpike() error = %v", err)
	}

	tree[file.Path] = &fstest.MapFile{Data: []byte(change(t, file.Path, string(file.Content),
		records.SetField("status", "done"), records.SetSection("findings", "Yes.")))}

	spike := readWithoutProblems(t, tree).Iterations[0].Items[2]
	if spike.Uncertainties != text || spike.Findings != "Yes." {
		t.Errorf("spike = %+v, want both sections", spike)
	}
}

func TestABlockThatNeverClosesIsAProblemWhereItOpens(t *testing.T) {
	for _, c := range []struct {
		opening string
		line    int
		says    string
	}{
		{"```sh\na\n", 8, "code fence"},
		{"- ```sh\ngo test\n```\n", 10, "code fence"},
		{"a\n\n<!-- b\n", 10, "HTML"},
	} {
		tree := sampleTree()
		tree[spikePath].Data = []byte("---\ntitle: a\nstatus: done\nposition: 1\ntime_box: 2h\n---\n## Uncertainties\n" +
			c.opening + "## Findings\nYes.\n")
		project := read(t, tree)

		checkProblems(t, project, []expected{{spikePath, c.line, c.says}})
		for _, section := range []string{"uncertainties", "findings"} {
			changed, err := project.Change(spikePath, tree[spikePath].Data, records.SetSection(section, "new"))
			if err == nil || changed != nil || !strings.Contains(err.Error(), project.Problems[0].Error()) {
				t.Errorf("Change() of %s = %s, %v, want the problem of the open block", section, changed, err)
			}
		}
	}
}

func TestASectionBeforeTheOneWithAnOpenFenceCanBeChanged(t *testing.T) {
	before := storyTop + "## Acceptance criteria\na\n## Notes\n```\n"

	got := change(t, storyPath, before, records.SetSection("acceptance_criteria", "b"))

	checkReplaced(t, before, got, "criteria\na\n", "criteria\nb\n")
}
