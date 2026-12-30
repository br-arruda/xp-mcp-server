package records_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

type expected struct {
	path string
	line int
	says string
}

const (
	storyPath     = "sample/it06/S066.md"
	spikePath     = "sample/it06/K074/README.md"
	iterationPath = "sample/it06/iteration.md"
	projectPath   = "sample/project.md"
)

func checkProblems(t *testing.T, project records.Project, want []expected) {
	t.Helper()
	matches := len(project.Problems) == len(want)
	for n := 0; matches && n < len(want); n++ {
		got := project.Problems[n]
		matches = got.Path == want[n].path && got.Line == want[n].line && strings.Contains(got.Text, want[n].says)
	}
	if !matches {
		t.Errorf("problems =\n%s\nwant\n%v", listed(project.Problems), want)
	}
}

func listed(problems []records.Problem) string {
	var out strings.Builder
	for _, problem := range problems {
		fmt.Fprintln(&out, problem.Error())
	}
	return out.String()
}

func TestABrokenRecordSaysWhereAndWhatToCorrectAndHidesNoOther(t *testing.T) {
	criteria := "\n## Acceptance criteria\n\nOne\n"
	cases := []struct {
		name, path, content string
		want                []expected
	}{
		{"an empty file", storyPath, "", []expected{{storyPath, 1, "must start with a line ---"}}},
		{"text before the fields", storyPath, "\n" + storyFile, []expected{{storyPath, 1, "must start with a line ---"}}},
		{"no closing mark", storyPath, "---\ntitle: a\n", []expected{{storyPath, 1, "has no closing line ---"}}},
		{
			"no closing mark, with another one in the text", storyPath,
			"---\ntitle: a\nstatus: pending\npriority: high\n" + criteria + "\n---\n",
			[]expected{{storyPath, 6, "closing line --- is missing before this heading"}},
		},
		{
			"YAML that does not parse", storyPath, "---\nstatus: pending\ntitle: one: two\n---\n" + criteria,
			[]expected{{storyPath, 3, "between quotes"}},
		},
		{
			"a quote that never closes", storyPath, "---\nstatus: pending\ntitle: 'one\npriority: high\n---\n" + criteria,
			[]expected{{storyPath, 3, "between quotes"}},
		},
		{"a control character", storyPath, "---\ntitle: \x01\n---\n", []expected{{storyPath, 0, "control characters"}}},
		{
			"a line break that only YAML sees", storyPath, "---\nstatus: pending\ntitle: 'a\u2028b'\n---\n",
			[]expected{{storyPath, 3, "U+2028"}},
		},
		{"a closing mark with text after it", storyPath, "---\ntitle: a\n--- b\n---\n", []expected{{storyPath, 0, "more than one"}}},
		{"a byte order mark", storyPath, "\ufeff" + storyFile, []expected{{storyPath, 1, "byte order mark"}}},
		{
			"a position, which no item has any more", storyPath, "---\ntitle: a\nstatus: pending\nposition: 1\n---\n" + criteria,
			[]expected{{storyPath, 4, `a story has no field "position"`}},
		},
		{"fields that are a list", storyPath, "---\n- title\n---\n", []expected{{storyPath, 2, "name: value"}}},
		{"fields inside braces", storyPath, "---\n{title: a}\n---\n", []expected{{storyPath, 2, "start of its own line"}}},
		{"two YAML documents", storyPath, "---\ntitle: a\n...\nstatus: pending\n---\n", []expected{{storyPath, 0, "more than one"}}},
		{
			"nothing in it", storyPath, "---\n# nothing\n---\n",
			[]expected{
				{storyPath, 0, `"title" is missing`}, {storyPath, 0, `"status" is missing`},
				{storyPath, 0, `"## Acceptance criteria" is missing`},
			},
		},
		{
			"empty fields", storyPath, "---\ntitle: \"\"\nstatus:\npriority: ~\norigin:\n---\n" + criteria,
			[]expected{{storyPath, 2, `"title" is empty`}, {storyPath, 3, `"status" is empty`}},
		},
		{
			"fields with values that are not accepted", storyPath,
			"---\ntitle: [a]\nstatus: doing\npriority: first\npoints: 4\ncreated_at: yesterday\n---\n" + criteria,
			[]expected{
				{storyPath, 2, `"title" holds a list`}, {storyPath, 3, "pending, in_progress, done, discarded or deleted"},
				{storyPath, 4, "insane, high, normal, low or lowest"}, {storyPath, 5, "1, 2, 3, 5, 8, 13 or 21"}, {storyPath, 6, "2026-01-31"},
			},
		},
		{
			"a field that a story does not have, and one twice", storyPath,
			"---\ntitle: a\nstatus: pending\npriority: high\ntime_box: 2h\ntitle: b\n---\n" + criteria,
			[]expected{{storyPath, 5, `a story has no field "time_box"`}, {storyPath, 6, `"title" is written twice`}},
		},
		{
			"a discard with no reason", storyPath, "---\ntitle: a\nstatus: discarded\npriority: high\n---\n" + criteria,
			[]expected{{storyPath, 0, `"discard_reason" is missing`}},
		},
		{
			"an empty section", storyPath, "---\ntitle: a\nstatus: pending\npriority: high\n---\n\n## Acceptance criteria\n\n## Notes\n\na\n",
			[]expected{{storyPath, 7, `"## Acceptance criteria" is empty`}},
		},
		{
			"a section twice", storyPath, "---\ntitle: a\nstatus: pending\npriority: high\n---\n" + criteria + criteria,
			[]expected{{storyPath, 11, `"## Acceptance criteria" is written twice`}},
		},
		{
			"a section only inside a code fence", storyPath, "---\ntitle: a\nstatus: pending\npriority: high\n---\n~~~" + criteria + "~~~\n",
			[]expected{{storyPath, 0, `"## Acceptance criteria" is missing`}},
		},
		{
			"a done spike with no time box and no findings", spikePath,
			"---\ntitle: a\nstatus: done\npriority: high\n---\n## Uncertainties\nOne\n",
			[]expected{{spikePath, 0, `"time_box" is missing`}, {spikePath, 0, `"## Findings" is missing`}},
		},
		{
			"a pending spike with empty findings", spikePath,
			"---\ntitle: a\nstatus: pending\npriority: high\ntime_box: 2h\n---\n## Uncertainties\nOne\n## Findings\n", nil,
		},
		{
			"a closed iteration with no ending", iterationPath, "---\ntitle: a\nstatus: closed\n---\n",
			[]expected{{iterationPath, 0, `"ending" is missing`}},
		},
		{
			"an iteration that ended with no reason", iterationPath, "---\ntitle: a\nstatus: closed\nending: ended\n---\n",
			[]expected{{iterationPath, 0, `"reason" is missing`}},
		},
		{
			"settings that are not accepted", projectPath,
			"---\nlanguage:\n  mode: fixed\nstorage:\n  decision:\n    path: docs/\n  contracts:\n    storage: cloud\nsections: none\n---\n",
			[]expected{
				{projectPath, 5, `no field "storage.decision"`}, {projectPath, 8, "repository or local"},
				{projectPath, 9, `"sections" needs its own fields`},
				{projectPath, 0, `"language.language" is missing`}, {projectPath, 0, `"storage.contracts.path" is missing`},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tree := sampleTree()
			tree[c.path].Data = []byte(c.content)

			project := read(t, tree)

			checkProblems(t, project, c.want)
			if len(project.Iterations) != 1 || len(project.Iterations[0].Items) != 2 {
				t.Errorf("iterations = %+v, want every record", project.Iterations)
			}
		})
	}
}

func TestAValueThatIsNotAcceptedIsLeftEmptyAndTheOthersAreRead(t *testing.T) {
	tree := sampleTree()
	tree[storyPath].Data = []byte(strings.Replace(storyFile, "in_progress", "doing", 1))

	story := read(t, tree).Iterations[0].Items[0]

	if story.Status != "" || story.Title != "Retry an upload that was cut" || story.Points != 3 {
		t.Errorf("story = %+v, want it without the status", story)
	}
}

func TestTheSilentTrapsOfYAMLAreProblems(t *testing.T) {
	rest := "status: pending # since Monday\npriority: high\n---\n## Acceptance criteria\nOne\n"
	cases := []struct {
		name, fields string
		want         []expected
	}{
		{"a text cut by a comment", "title: closes #12 and # 13\n", []expected{{storyPath, 2, `"title" is cut`}}},
		{"a text that is all a comment", "title: a\norigin: #12\n", []expected{{storyPath, 3, `"origin" is cut`}}},
		{"a comment beside the name, with the value below", "title: a\norigin:   # why\n  K074\n", nil},
		{"a text on two lines cut by a comment", "title: a\n  b # c\n", []expected{{storyPath, 2, `"title" is cut`}}},
		{"a comment after a quoted text", "title: 'a # b' # c\n", nil},
		{"a list item joined to the text above", "title: a\n  b\n\n  - c\n", []expected{{storyPath, 5, "joined"}}},
		{"a list where one value goes", "title: a\norigin:\n  - b\n", []expected{{storyPath, 4, `"origin" holds a list`}}},
		{"a dash inside a text on one line", "title: a - b\n", nil},
		{"a text on two lines", "title: a -\n  b\n", nil},
		{"a text that ends with a space that is not of YAML", "title: a\u00a0\n", nil},
		{"a block with a dash", "title: >-\n  a\n  - b # c\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tree := sampleTree()
			tree[storyPath].Data = []byte("---\n" + c.fields + rest)

			checkProblems(t, read(t, tree), c.want)
		})
	}
}

func TestANameThatAlmostIsTheNameOfARecordSaysTheRightOne(t *testing.T) {
	cases := []struct {
		path string
		want []expected
	}{
		{"sample/it06/S67.md", []expected{{"sample/it06/S67.md", 0, "S067.md"}}},
		{"sample/it06/S0067.md", []expected{{"sample/it06/S0067.md", 0, "S067.md"}}},
		{"sample/it06/s067.md", []expected{{"sample/it06/s067.md", 0, "S067.md"}}},
		{"sample/it06/S-7.md", []expected{{"sample/it06/S-7.md", 0, "S007.md"}}},
		{"sample/it06/S067-retry.MD", []expected{{"sample/it06/S067-retry.MD", 0, "S067.md"}}},
		{"sample/it06/S067/README.md", []expected{{"sample/it06/S067", 0, "S067.md"}}},
		{"sample/it06/K075.md", []expected{{"sample/it06/K075.md", 0, "K075/README.md"}}},
		{"sample/it06/K75/README.md", []expected{{"sample/it06/K75", 0, "K075/README.md"}}},
		{"sample/it06/K075/readme.md", []expected{{"sample/it06/K075/README.md", 0, "does not exist"}}},
		{"sample/it07/notes.md", []expected{{"sample/it07/iteration.md", 0, "does not exist"}}},
		{"sample/it7/iteration.md", []expected{{"sample/it7", 0, "it07"}}},
		{"sample/iteration-7/iteration.md", []expected{{"sample/iteration-7", 0, "it07"}}},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			tree := sampleTree()
			content := storyFile
			if strings.HasSuffix(c.path, "iteration.md") {
				content = iterationFile
			}
			tree[c.path] = &fstest.MapFile{Data: []byte(content)}

			checkProblems(t, read(t, tree), c.want)
		})
	}
}

func TestTheItemsOfAnIterationWithAnAlmostRightNameAreNotHidden(t *testing.T) {
	tree := sampleTree()
	tree["sample/it7/iteration.md"] = &fstest.MapFile{Data: []byte(iterationFile)}
	tree["sample/it7/S067.md"] = &fstest.MapFile{Data: []byte(storyFile)}

	iterations := read(t, tree).Iterations

	if len(iterations) != 2 || len(iterations[1].Items) != 1 || iterations[1].Items[0].Path != "sample/it7/S067.md" {
		t.Errorf("iterations = %+v, want the story 67 in the second", iterations)
	}
}

func TestAnItemOutsideAnIterationIsAProblemAndItsNumberCounts(t *testing.T) {
	for file, place := range map[string]string{
		"sample/S099.md":               "sample/S099.md",
		"sample/K099/main.go":          "sample/K099",
		"sample/drafts/old/S099.md":    "sample/drafts/old/S099.md",
		"sample/drafts/K099/README.md": "sample/drafts/K099",
	} {
		tree := sampleTree()
		tree[file] = &fstest.MapFile{Data: []byte(storyFile)}
		project := read(t, tree)

		checkProblems(t, project, []expected{{place, 0, "move it into the folder of an iteration"}})
		created, err := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"})
		checkPath(t, created, err, "sample/it06/S100.md")
	}
}

func TestSectionsThatCannotBeToldAreOneProblemInTheProject(t *testing.T) {
	portuguese := strings.Replace(storyFile, "Acceptance criteria", "Critérios", 1)
	for name, c := range map[string]struct {
		settings string
		line     int
		says     string
	}{
		"two with the same name":                       {"---\nsections:\n  findings: Notas\n  uncertainties: notas\n---\n", 4, "same name"},
		"one with the name of a default":               {"---\nsections:\n  findings: Uncertainties\n---\n", 3, "same name"},
		"one of before with the name of a new default": {"---\nsections:\n  findings: Result\n---\n", 3, `give another to one of them under sections, such as "result: Another name"`},
		"a wrong value":                                {"---\nsections:\n  acceptance_criteria: [Critérios]\n---\n", 3, "holds a list"},
		"a wrong name":                                 {"---\nsections:\n  criteria: Critérios\n---\n", 3, "no field"},
		"a wrong name of the group":                    {"---\nsection:\n  acceptance_criteria: Critérios\n---\n", 2, "no field"},
		"a section outside the group":                  {"---\nacceptance_criteria: Critérios\n---\n", 2, "no field"},
		"a name that starts with #":                    {"---\nsections:\n  findings: '#1'\n---\n", 3, "cannot be a heading"},
		"a name that ends in #":                        {"---\nsections:\n  findings: 'Notas #'\n---\n", 3, "cannot be a heading"},
		"the group twice":                              {"---\nsections:\nsections:\n  findings: a\n---\n", 3, "twice"},
		"settings that do not parse":                   {"---\nsections: a: b\n---\n", 2, "not valid YAML"},
	} {
		t.Run(name, func(t *testing.T) {
			tree := sampleTree()
			tree[projectPath].Data = []byte(c.settings)
			tree[storyPath].Data = []byte(portuguese)
			project := read(t, tree)

			checkProblems(t, project, []expected{{projectPath, c.line, c.says}})
			_, creating := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"})
			_, changing := project.Change(storyPath, []byte(portuguese), records.SetSection("acceptance_criteria", "a"))
			for _, err := range []error{creating, changing} {
				if err == nil || !strings.HasPrefix(err.Error(), project.Problems[0].Error()) {
					t.Errorf("error = %v, want one that starts with %v", err, project.Problems[0])
				}
			}
		})
	}
}

func TestAnotherProblemOfTheSettingsDoesNotHideTheNamesOfTheSections(t *testing.T) {
	tree := sampleTree()
	tree[projectPath].Data = []byte("---\nlanguage:\n  mode: other\nsections:\n  acceptance_criteria: C#\nstorage: a\n---\n")
	tree[storyPath].Data = []byte(strings.Replace(storyFile, "Acceptance criteria", "C#", 1))

	project := read(t, tree)

	checkProblems(t, project, []expected{{projectPath, 3, "repository, user or fixed"}, {projectPath, 6, `"storage" needs`}})
	if project.Iterations[0].Items[0].AcceptanceCriteria == "" {
		t.Error("the criteria were not read")
	}
}

func TestAProjectWithoutItsFileIsAProblemAndItsRecordsAreRead(t *testing.T) {
	tree := sampleTree()
	delete(tree, projectPath)

	project := read(t, tree)

	checkProblems(t, project, []expected{{projectPath, 0, "does not exist; create it"}})
	if _, err := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"}); err == nil ||
		!strings.HasPrefix(err.Error(), project.Problems[0].Error()) {
		t.Errorf("NewStory() error = %v, want one that starts with %v", err, project.Problems[0])
	}
	if len(project.Iterations) != 1 {
		t.Errorf("iterations = %+v, want one", project.Iterations)
	}
}

func TestANumberInTwoFilesIsAProblemNamingTheOther(t *testing.T) {
	tree := sampleTree()
	tree["sample/it06/K066/README.md"] = &fstest.MapFile{Data: []byte(spikeFile)}
	tree["sample/it07/iteration.md"] = &fstest.MapFile{Data: []byte(iterationFile)}
	tree["sample/it07/S074.md"] = &fstest.MapFile{Data: []byte(storyFile)}
	tree["sample/it7/iteration.md"] = &fstest.MapFile{Data: []byte(iterationFile)}

	checkProblems(t, read(t, tree), []expected{
		{"sample/it7", 0, "it07"},
		{storyPath, 0, "66 is also the number of sample/it06/K066/README.md"},
		{"sample/it07/S074.md", 0, "74 is also the number of " + spikePath},
		{"sample/it7/iteration.md", 0, "7 is also the number of sample/it07/iteration.md"},
	})
}

func TestAProblemIsWrittenWithItsPathAndItsLineWhenThereIsOne(t *testing.T) {
	withLine := records.Problem{Path: "a.md", Line: 3, Text: "b"}
	without := records.Problem{Path: "a.md", Text: "b"}

	if withLine.Error() != "a.md:3: b" || without.Error() != "a.md: b" {
		t.Errorf("problems = %q and %q", withLine.Error(), without.Error())
	}
}

func TestAFolderWithoutItsFileIsToldByWhatItWouldBe(t *testing.T) {
	tree := fstest.MapFS{
		projectPath:              {Data: []byte("---\n---\n")},
		"sample/it06/K074/a.txt": {Data: []byte("a")},
	}

	project, err := records.Read(tree, "sample")

	if err != nil {
		t.Fatal(err)
	}
	checkProblems(t, project, []expected{
		{iterationPath, 0, "create it, or move the folder, with all that is in it, out of the records"}, {spikePath, 0, "create it, or move the folder, with all that is in it, out of the records"},
	})
}

func TestALineThatEndsInTwoCarriageReturnsIsToldAsAProblem(t *testing.T) {
	content := strings.ReplaceAll("---\ntitle: a\nstatus: pending\norigin: b\n---\n", "\n", "\r\r\n")

	problems := read(t, sampleTree()).ProblemsWith("sample/backlog/S067.md", []byte(content))

	if len(problems) != 1 || problems[0].Line != 2 || !strings.Contains(problems[0].Text, "U+000D") {
		t.Errorf("the problems are %v, want the hidden character of the line 2", problems)
	}
}
