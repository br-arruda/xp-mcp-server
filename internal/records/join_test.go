package records_test

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheNumbersOfAProjectAreToldByThePathsOfItsFiles(t *testing.T) {
	iterations, items := records.Numbered([]string{
		"sample/project.md", "sample/it01/iteration.md", "sample/it01/S001.md", "sample/it02/K004/README.md",
		"sample/it02/K004/code/S009.md", "sample/it02/S05.md", "sample/it3/S006.md", "sample/S007.md",
	})

	if got, want := fmt.Sprint(iterations, items), "map[1:sample/it01 2:sample/it02] map[1:sample/it01/S001.md 4:sample/it02/K004]"; got != want {
		t.Errorf("Numbered() = %s, want %s", got, want)
	}
	for place, want := range map[string]string{"sample/it01/S001.md": "sample/it01/S012.md", "sample/it02/K004": "sample/it02/K012"} {
		if got := records.ItemPlace(place, 12); got != want {
			t.Errorf("ItemPlace(%s) = %s, want %s", place, got, want)
		}
	}
	if got := records.IterationPlace("sample/it01", 3); got != "sample/it03" {
		t.Errorf("IterationPlace() = %s, want sample/it03", got)
	}
}

func TestTheLastNumbersCountANameThatIsAlmostRight(t *testing.T) {
	project, err := records.Read(fstest.MapFS{
		"sample/it04/iteration.md": {}, "sample/it04/S002.md": {}, "sample/it04/S88-b.md": {},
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
		"sample/project.md": "the settings of sample", "sample/it05/iteration.md": "iteration 5 of sample",
		"sample/it05/S084.md": "story 84 of sample", "sample/it05/K085/code.go": "spike 85 of sample",
		"sample/it05/notes.md": "sample/it05/notes.md", "README.md": "README.md",
	} {
		if got := records.Describe(file); got != want {
			t.Errorf("Describe(%s) = %q, want %q", file, got, want)
		}
	}
}

func TestTheDateOfAChangeIsTheLaterOne(t *testing.T) {
	record := func(date, text string) string {
		return "---\ntitle: a\n" + date + "---\n\n" + text + "\nupdated_at: 2020-01-01\n"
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
	const base = "---\ntitle: a\n---\n\nText"
	for _, text := range []string{"---\r\ntitle: a\n---\n\nMore", "---\ntitle: a\n---\n\nMore\r", "---\r\ntitle: a\n---\n\nMore\r"} {
		for name, sides := range map[string][3]string{"both sides": {base, text, text}, "ours": {base, text, base}, "theirs": {base, base, text}} {
			got, clean, err := records.Join([]byte(sides[0]), []byte(sides[1]), []byte(sides[2]), marked)
			if err != nil || !clean || string(got) != text {
				t.Errorf("%s: Join() = %q, %v, %v, want %q", name, got, clean, err, text)
			}
		}
	}
}
