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

func TestTheDateOfAChangeIsMadeTheLaterOneInTheThreeVersions(t *testing.T) {
	record := func(date, text string) string {
		return "---\ntitle: a\n" + date + "---\n\n" + text + "\nupdated_at: 2020-01-01\n"
	}
	const old, first, last = "updated_at: 2026-01-01\n", "updated_at: 2026-01-02T10:00:00.000Z\n", "updated_at: \"2026-01-03\"\n"
	for name, test := range map[string]struct{ base, ours, theirs, wantBase, wantOurs, wantTheirs string }{
		"theirs is later":   {old, first, last, last, last, last},
		"ours is later":     {old, last, first, last, last, last},
		"none in the base":  {"", first, last, "", last, last},
		"taken out of ours": {old, "", last, old, "", last},
		"not a date":        {old, "updated_at: soon\n", last, old, "updated_at: soon\n", last},
	} {
		base, ours, theirs := records.WithTheLastUpdate([]byte(record(test.base, "x")), []byte(record(test.ours, "y")), []byte(record(test.theirs, "z")))

		if string(base) != record(test.wantBase, "x") || string(ours) != record(test.wantOurs, "y") || string(theirs) != record(test.wantTheirs, "z") {
			t.Errorf("%s: WithTheLastUpdate() = %s%s%s", name, base, ours, theirs)
		}
	}
}
