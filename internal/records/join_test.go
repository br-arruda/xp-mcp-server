package records_test

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheNumbersOfAProjectAreToldByThePathsOfItsFiles(t *testing.T) {
	iterations, items := records.Numbered([]string{
		"sample/project.md", "sample/iterations/01.md", "sample/iterations/02.md", "sample/iterations/3.md", "sample/stories/S001.md", "sample/spikes/K004/README.md",
		"sample/spikes/K004/code/S009.md", "sample/stories/S05.md", "sample/bugs/S006.md", "sample/S007.md",
	})

	if got, want := fmt.Sprint(iterations, items), "map[1:sample/iterations/01.md 2:sample/iterations/02.md] map[1:sample/stories/S001.md 4:sample/spikes/K004]"; got != want {
		t.Errorf("Numbered() = %s, want %s", got, want)
	}
	for place, want := range map[string]string{"sample/stories/S001.md": "sample/stories/S012.md", "sample/spikes/K004": "sample/spikes/K012"} {
		if got := records.ItemPlace(place, 12); got != want {
			t.Errorf("ItemPlace(%s) = %s, want %s", place, got, want)
		}
	}
	if got := records.IterationPlace("sample/iterations/01.md", 3); got != "sample/iterations/03.md" {
		t.Errorf("IterationPlace() = %s, want sample/iterations/03.md", got)
	}
}

func TestTheLastNumbersCountANameThatIsAlmostRight(t *testing.T) {
	project, err := records.Read(fstest.MapFS{
		"sample/iterations/04.md": {}, "sample/stories/S002.md": {}, "sample/stories/S88-b.md": {},
	}, "sample")
	if err != nil {
		t.Fatal(err)
	}

	if iteration, item := project.LastNumbers(); iteration != 4 || item != 88 {
		t.Errorf("LastNumbers() = %d, %d, want 4, 88", iteration, item)
	}
}

func TestARecordIsDescribedAsAPersonNamesIt(t *testing.T) {
	for file, want := range map[string]string{
		"sample/project.md": "the settings of sample", "sample/iterations/05.md": "iteration 5 of sample",
		"sample/stories/S084.md": "story 84 of sample", "sample/spikes/K085/code.go": "spike 85 of sample",
		"sample/iterations/notes.md": "sample/iterations/notes.md", "README.md": "README.md",
	} {
		if got := records.Describe(file); got != want {
			t.Errorf("Describe(%s) = %q, want %q", file, got, want)
		}
	}
}

func TestTheDateOfAChangeIsTheLaterOne(t *testing.T) {
	record := func(date, text string) string {
		return "---\n" + date + "---\n# a\n\n" + text + "\nupdated_at: 2020-01-01\n"
	}
	const old, first, last = "updated_at: 2026-01-01\n", "updated_at: 2026-01-02T10:00:00.000Z\n", "updated_at: \"2026-01-03\"\n"
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"theirs is later":   {old, first, last, last},
		"ours is later":     {old, last, first, last},
		"none in the base":  {"", first, last, last},
		"taken out of ours": {old, "", last, "<\n=\n" + last + ">\n"},
		"not a date":        {old, "updated_at: soon\n", last, "<\nupdated_at: soon\n=\n" + last + ">\n"},
	} {
		got, clean, err := records.Join([]byte(record(test.base, "x")), []byte(record(test.ours, "x")), []byte(record(test.theirs, "z")), marked)

		if err != nil || clean != (test.want == last) || string(got) != record(test.want, "z") {
			t.Errorf("%s: Join() = %v, %v\n%s", name, clean, err, got)
		}
	}
}

func TestAJoinKeepsTheEndOfAFileWithNoLastLineEnd(t *testing.T) {
	const base = "---\n---\n# a\n\nText"
	for _, text := range []string{"---\r\n---\n# a\n\nMore", "---\n---\n# a\n\nMore\r", "---\r\n---\n# a\n\nMore\r"} {
		for name, sides := range map[string][3]string{"both sides": {base, text, text}, "ours": {base, text, base}, "theirs": {base, base, text}} {
			got, clean, err := records.Join([]byte(sides[0]), []byte(sides[1]), []byte(sides[2]), marked)
			if err != nil || !clean || string(got) != text {
				t.Errorf("%s: Join() = %q, %v, %v, want %q", name, got, clean, err, text)
			}
		}
	}
}
