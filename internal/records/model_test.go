package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

func TestTheMarkOfTheModelIsItsNumberAndTheReleaseThatRaisedIt(t *testing.T) {
	for content, want := range map[string]records.ModelMark{
		"2\nxp 0.9.0\n":           {Version: 2, Release: "0.9.0"},
		"2\nxp 0.9.0-dev.1+abc\n": {Version: 2, Release: "0.9.0-dev.1+abc"},
		"2\n":                     {Version: 2},
		"3":                       {Version: 3},
		" 12 \r\n":                {Version: 12},
	} {
		got, err := records.ReadModel([]byte(content))
		if err != nil || got != want {
			t.Errorf("ReadModel(%q) = %+v, %v, want %+v", content, got, err, want)
		}
	}
	if got := (records.ModelMark{Version: 2, Release: "not a release"}).Content(); string(got) != "2\n" {
		t.Errorf("Content() = %q, want the number alone for what is not a release", got)
	}
	for _, mark := range []records.ModelMark{{Version: 2, Release: "0.9.0"}, {Version: 2}} {
		if again, err := records.ReadModel(mark.Content()); err != nil || again != mark {
			t.Errorf("ReadModel(%q) = %+v, %v, want %+v", mark.Content(), again, err, mark)
		}
	}
}

func TestAMarkOfTheModelThatIsNoNumberSaysWhatToWrite(t *testing.T) {
	for _, content := range []string{"", "two\n", "0\n", "-1\n", "2\nby hand\n", "2\nxp 0.9.0\nmore\n", "2\nxp x; touch pwned\n", "2\nxp 0.9\n", "2\nxp 0.9.0 now\n"} {
		if _, err := records.ReadModel([]byte(content)); err == nil || !strings.Contains(err.Error(), "a number") {
			t.Errorf("ReadModel(%q) error = %v, want one that asks for a number", content, err)
		}
	}
}

func TestWithoutItsFileTheRecordsAreOfTheFirstModel(t *testing.T) {
	if got := records.FirstModel; got != (records.ModelMark{Version: 1}) {
		t.Errorf("FirstModel = %+v, want version 1", got)
	}
}
