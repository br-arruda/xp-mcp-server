package records_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const storyTop = "---\ntitle: a\nstatus: pending\npriority: high\n---\n"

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

			got := change(t, storyPath, before, records.SetSection("acceptance_criteria", "- [ ] NEW"))
			checkReplaced(t, before, got, "criteria\n"+text, "criteria\n- [ ] NEW\n")

			windows := change(t, storyPath, string(withWindowsLineEnds(before)), records.SetSection("acceptance_criteria", "- [ ] NEW"))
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
		tree[spikePath].Data = []byte("---\ntitle: a\nstatus: done\npriority: high\ntime_box: 2h\n---\n## Uncertainties\n" +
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

	checkReplaced(t, before, got, "criteria\na\n", "criteria\n- [ ] b\n")
}

const spikeTop = "---\ntitle: a\nstatus: done\npriority: high\ntime_box: 2h\n---\n## Uncertainties\n"

func TestALineThatLooksLikeAHeadingAndIsNotOneIsAProblemAndIsNeverReplaced(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		line int
	}{
		"right below HTML":                        {"<details>\na\n</details>\n## Findings\nYes.\n", 11},
		"indented below HTML":                     {"</details>\n   ## Findings\nYes.\n", 9},
		"with a tab":                              {"</details>\n##\tFindings\nYes.\n", 9},
		"in a comment that closes":                {"<!--\n## Findings\n-->\n", 9},
		"in an item of a list":                    {"- a\n\n  ## Findings\n", 10},
		"in a fence of an item that never closes": {"- ```\n  ## Findings\n\nb\n", 9},
	} {
		t.Run(name, func(t *testing.T) {
			for _, content := range [][]byte{[]byte(spikeTop + c.text), withWindowsLineEnds(spikeTop + c.text)} {
				tree := sampleTree()
				tree[spikePath].Data = content
				project := read(t, tree)

				checkProblems(t, project, []expected{{spikePath, c.line, "put an empty line before it"}})
				for _, section := range []string{"uncertainties", "findings"} {
					changed, err := project.Change(spikePath, content, records.SetSection(section, "New"))
					if err == nil || changed != nil || err.Error() != project.Problems[0].Error() {
						t.Errorf("Change() of %s = %s, %v, want the problem of the line", section, changed, err)
					}
				}
			}
		})
	}
}

func TestALineThatLooksLikeAHeadingInACodeBlockThatClosesIsText(t *testing.T) {
	for _, text := range []string{
		"```\n## Findings\n```\n", "- ```\n  ## Findings\n  ```\n", "- a\n  ~~~~ md\n  ## Findings\n  ~~~\n  ~~~~~\n",
		"> ## Findings\n", "- ## Findings\n", "    ## Findings\n",
	} {
		before := spikeTop + text + "## Findings\nYes.\n"
		tree := sampleTree()
		tree[spikePath].Data = []byte(before)

		checkProblems(t, read(t, tree), nil)
		checkReplaced(t, before, change(t, spikePath, before, records.SetSection("uncertainties", "New")), "Uncertainties\n"+text, "Uncertainties\nNew\n")
	}
}

func TestASectionAwayFromALineThatLooksLikeAHeadingCanBeChanged(t *testing.T) {
	before := spikeTop + "a\n## Findings\n</details>\n## Notes\n"

	checkReplaced(t, before, change(t, spikePath, before, records.SetSection("uncertainties", "b")), "Uncertainties\na\n", "Uncertainties\nb\n")
}

func TestAHeadingOfAnotherLevelDoesNotEndASection(t *testing.T) {
	before := spikeTop + "# One\n### Three\na\n## Findings\nYes.\n"

	checkReplaced(t, before, change(t, spikePath, before, records.SetSection("uncertainties", "b")), "# One\n### Three\na\n", "b\n")
}
