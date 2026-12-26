package records_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func storyWith(fields string) string {
	return strings.NewReplacer("priority: low\npoints: 3\n", fields, "theme: uploads\n", "").Replace(storyFile)
}

func TestAnItemSaysItsPriorityAndTheNumbersOfWhatItDependsOn(t *testing.T) {
	for written, want := range map[string][]int{
		"depends_on: [63, 77]\n":                    {63, 77},
		"depends_on:\n  - 63 # first\n  - \"77\"\n": {63, 77},
		"depends_on:\n- 63\n":                       {63},
		"depends_on: [63,\n  77\n  ]\n":             {63, 77},
		"depends_on: [63, 63]\n":                    {63},
		"depends_on: []\n":                          nil,
		"depends_on:\n":                             nil,
		"# what it needs\ndepends_on: [63] # why\n": {63},
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(storyWith("priority: high\n" + written))

		story := itemOf(t, readWithoutProblems(t, tree), 66)

		if story.Priority != "high" || !reflect.DeepEqual(story.DependsOn, want) {
			t.Errorf("with %q the story = %+v, want it high and depending on %v", written, story, want)
		}
	}
}

func itemOf(t *testing.T, project records.Project, number int) records.Item {
	t.Helper()
	for _, item := range project.Iterations[0].Items {
		if item.Number == number {
			return item
		}
	}
	t.Fatalf("there is no item %d", number)
	return records.Item{}
}

func TestAPriorityOrADependencyThatIsNotAcceptedIsAProblemAndTheNumbersThatCanBeReadStay(t *testing.T) {
	for written, want := range map[string]struct {
		says      string
		dependsOn []int
	}{
		"priority: urgent\n":         {`the field "priority" is "urgent"; write insane, high, normal, low or lowest`, nil},
		"depends_on: 63\n":           {`the field "depends_on" needs a list of numbers of stories, spikes and bugs, such as [63, 77]`, nil},
		"depends_on: [63, S077]\n":   {`"S077" in the field "depends_on" is not the number of a story, spike or bug; write whole numbers from 1, such as [63, 77]`, []int{63}},
		"depends_on: [0, 63]\n":      {`"0" in the field "depends_on" is not the number`, []int{63}},
		"depends_on: [[63]]\n":       {`"depends_on" holds a list or a group of fields inside the list; write whole numbers`, nil},
		"depends_on: [66, 63]\n":     {`the story 66 cannot depend on itself; take 66 out of "depends_on"`, []int{66, 63}},
		"depends_on:\n  number: 1\n": {`the field "depends_on" needs a list of numbers`, nil},
	} {
		tree := sampleTree()
		tree[storyPath].Data = []byte(storyWith(written))

		project := read(t, tree)

		if len(project.Problems) != 1 || !strings.Contains(project.Problems[0].Text, want.says) || project.Problems[0].Line < 4 {
			t.Errorf("with %q the problems = %v, want one with %q and its line", written, project.Problems, want.says)
		}
		if story := itemOf(t, project, 66); !reflect.DeepEqual(story.DependsOn, want.dependsOn) {
			t.Errorf("with %q the story depends on %v, want %v", written, story.DependsOn, want.dependsOn)
		}
	}
	tree := sampleTree()
	tree[spikePath].Data = []byte(strings.Replace(spikeFile, "time_box", "depends_on: [74]\ntime_box", 1))
	if problems := read(t, tree).Problems; len(problems) != 1 || !strings.Contains(problems[0].Text, "the spike 74 cannot depend on itself") {
		t.Errorf("problems = %v, want the spike that depends on itself", problems)
	}
}

func TestANewItemHasItsPriorityAndWhatItDependsOnOnlyWhenGiven(t *testing.T) {
	project := read(t, sampleTree())
	story, storyErr := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a", Priority: "high", DependsOn: []int{66, 74}})
	spike, spikeErr := project.NewSpike(records.NewSpike{Iteration: 6, Title: "a", TimeBox: "2h", Uncertainties: "a", Priority: "normal", DependsOn: []int{66}})
	plain, plainErr := project.NewStory(records.NewStory{Iteration: 6, Title: "a", AcceptanceCriteria: "a"})

	if storyErr != nil || !strings.Contains(string(story.Content), "\npriority: high\ndepends_on: [66, 74]\n") {
		t.Errorf("story = %s (%v), want both fields", story.Content, storyErr)
	}
	if spikeErr != nil || !strings.Contains(string(spike.Content), "\npriority: normal\ndepends_on: [66]\n") {
		t.Errorf("spike = %s (%v), want both fields", spike.Content, spikeErr)
	}
	if plainErr != nil || strings.Contains(string(plain.Content), "priority") || strings.Contains(string(plain.Content), "depends_on") {
		t.Errorf("story = %s (%v), want neither field", plain.Content, plainErr)
	}
	for says, asked := range map[string]records.NewStory{
		"write insane, high, normal, low or lowest": {Priority: "urgent"},
		"the story 75 cannot depend on itse":        {DependsOn: []int{75}},
	} {
		asked.Iteration, asked.Title, asked.AcceptanceCriteria = 6, "a", "a"
		if _, err := project.NewStory(asked); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("NewStory(%+v) error = %v, want one with %q", asked, err, says)
		}
	}
}

func TestWhatAnItemDependsOnIsWrittenOnOneLineWhateverFormItHad(t *testing.T) {
	for before, want := range map[string]string{
		"":                                    "depends_on: [7, 8]\n---\n",
		"depends_on: [63] # why\n":            "\ndepends_on: [7, 8] # why\ncreated_at",
		"depends_on:\n- 63\n- 77\n":           "\ndepends_on: [7, 8]\ncreated_at",
		"depends_on:\n  - 63\n# of another\n": "\ndepends_on: [7, 8]\n# of another\ncreated_at",
		"depends_on:\n":                       "\ndepends_on: [7, 8]\ncreated_at",
	} {
		project := read(t, sampleTree())

		content, err := project.Change(storyPath, []byte(storyWith(before)), records.SetField("depends_on", []int{7, 8}))

		if err != nil || !strings.Contains(string(content), want) {
			t.Errorf("from %q Change() = %s (%v), want %q", before, content, err, want)
		}
	}
}

func TestTheNumbersThatAnItemGotHereFollowTheRecordsAndTheRestOfItsFileStays(t *testing.T) {
	for _, c := range []struct{ name, base, ours, want string }{
		{"a new item", "", "depends_on: [3, 30, 4]", "depends_on: [10, 30, 11]"},
		{"a list on several lines", "", "depends_on:\n  - 3 # first\n  - \"4\"\n# 3 and 4", "depends_on:\n  - 10 # first\n  - \"11\"\n# 3 and 4"},
		{"a number that was there before", "depends_on: [3]", "depends_on: [3, 4]", "depends_on: [3, 11]"},
		{"no list", "", "points: 3", "points: 3"},
		{"what is no number", "", "depends_on: [x, 3]", "depends_on: [x, 10]"},
	} {
		file := func(fields string) []byte {
			return fmt.Appendf(nil, "---\r\ntitle: 3\r\n%s\r\n---\r\n\r\nSee 3.\r\n", fields)
		}
		var base []byte
		if c.base != "" {
			base = file(c.base)
		}

		if got := records.FollowNumbers(base, file(c.ours), map[int]int{3: 10, 4: 11}); string(got) != string(file(c.want)) {
			t.Errorf("%s: FollowNumbers() = %q, want %q", c.name, got, file(c.want))
		}
	}
	if broken := []byte("no record 3"); string(records.FollowNumbers(nil, broken, map[int]int{3: 10})) != string(broken) {
		t.Error("a file that is no record changed")
	}
}
