package records_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// It stands for git: it joins nothing that both changed, and shows the two between marks.
func marked(_, ours, theirs string) (string, bool, error) {
	return "<\n" + ours + "=\n" + theirs + ">\n", false, nil
}

const whole = `---
# of the person
title: a
status: pending # why
position: 1
updated_at: 2026-01-01
---

## Acceptance criteria

first

## Notes

old
`

func TestTwoVersionsOfARecordJoinByFieldAndBySection(t *testing.T) {
	with := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(whole) }
	for name, test := range map[string]struct{ base, ours, theirs, want string }{
		"fields beside each other": {
			ours: with("pending", "in_progress"), theirs: with("position: 1", "position: 2"), want: with("pending", "in_progress", "position: 1", "position: 2"),
		},
		"the same change on both":  {ours: with("title: a", "title: b"), theirs: with("title: a", "title: b", "old", "new"), want: with("title: a", "title: b", "old", "new")},
		"the later of the changes": {ours: with("-01\n", "-03\n", "old", "new"), theirs: with("-01\n", "-02\n", "first", "1st"), want: with("-01\n", "-03\n", "old", "new", "first", "1st")},
		"a field of one side, and one taken out of the other": {
			ours: with("position: 1\n", ""), theirs: with("position: 1\n", "position: 1\n# mine\ncolor: red\n"), want: with("position: 1\n", "# mine\ncolor: red\n"),
		},
		"a field more on each side": {
			ours: with("title: a\n", "title: a\nx: 1\n"), theirs: with("title: a\n", "title: a\ny: 1\n"), want: with("title: a\n", "title: a\ny: 1\nx: 1\n"),
		},
		"a comment and its field": {ours: with("# of the person", "# of a person"), theirs: with("title: a", "title: b"), want: with("# of the person", "# of a person", "title: a", "title: b")},
		"another order and another value": {
			ours: with("title: a\nstatus: pending # why\n", "status: pending # why\ntitle: a\n"), theirs: with("title: a", "title: b"),
			want: with("title: a\nstatus: pending # why\n", "status: pending # why\ntitle: b\n"),
		},
		"another value and another order": {
			ours: with("title: a", "title: b"), theirs: with("title: a\nstatus: pending # why\n", "status: pending # why\ntitle: a\n"),
			want: with("title: a\nstatus: pending # why\n", "status: pending # why\ntitle: b\n"),
		},
		"the last section and one after it": {
			ours: with("old", "new"), theirs: whole + "\n## Result\n\ngood\n", want: with("old", "new") + "\n## Result\n\ngood\n",
		},
		"the line ends of one side": {ours: with("\n", "\r\n"), theirs: with("title: a", "title: b"), want: with("title: a", "title: b", "\n", "\r\n")},
		"the line ends of the other, and no end of the last line": {
			ours: with("title: a", "title: b"), theirs: strings.TrimSuffix(with("\n", "\r\n"), "\r\n"), want: strings.TrimSuffix(with("title: a", "title: b", "\n", "\r\n"), "\r\n"),
		},
		"the last line has no end, and the other side writes more": {
			base: strings.TrimSuffix(whole, "\n"), ours: strings.TrimSuffix(with("old", "new"), "\n"), theirs: whole + "\n## Result\n\ngood\n",
			want: with("old", "new") + "\n## Result\n\ngood\n",
		},
		"a group of the settings": {
			base: "---\nlanguage:\n  records: en\n  # why\n  code: en\n---\n", ours: "---\nlanguage:\n  records: pt\n  # why\n  code: en\n---\n",
			theirs: "---\nlanguage:\n  records: en\n  # why\n  code: fr\n  talk: fr\n---\n", want: "---\nlanguage:\n  records: pt\n  # why\n  code: fr\n  talk: fr\n---\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			base := test.base
			if base == "" {
				base = whole
			}

			got, clean, err := records.Join([]byte(base), []byte(test.ours), []byte(test.theirs), marked)

			if err != nil || !clean || string(got) != test.want {
				t.Errorf("Join() = %v, %v\n%q\nwant\n%q", clean, err, got, test.want)
			}
		})
	}
}

func TestOnlyWhatBothChangedIsShownAsAConflict(t *testing.T) {
	with := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(whole) }
	for name, test := range map[string]struct{ ours, theirs, want string }{
		"a field": {
			ours: with("title: a", "title: b", "pending", "done"), theirs: with("title: a", "title: c", "old", "new"),
			want: with("title: a", "<\ntitle: b\n=\ntitle: c\n>", "pending", "done", "old", "new"),
		},
		"the text of a section": {
			ours: with("old", "mine"), theirs: with("old", "theirs", "first", "1st"),
			want: with("\n## Notes\n\nold", "<\n\n## Notes\n\nmine\n=\n\n## Notes\n\ntheirs\n>", "first", "1st"),
		},
		"a field that one took out": {
			ours: with("position: 1\n", ""), theirs: with("position: 1", "position: 2"), want: with("position: 1\n", "<\n=\nposition: 2\n>\n"),
		},
	} {
		got, clean, err := records.Join([]byte(whole), []byte(test.ours), []byte(test.theirs), marked)

		if err != nil || clean || string(got) != test.want {
			t.Errorf("%s: Join() = %v, %v\n%s\nwant\n%s", name, clean, err, got, test.want)
		}
	}
}

func TestWhatIsNotARecordOnBothSidesIsJoinedByItsLines(t *testing.T) {
	for name, pair := range map[string][2]string{
		"no fields":                          {"text\n", "other\n"},
		"a field twice":                      {"---\na: 1\na: 2\n---\n", "---\na: 1\n---\n"},
		"a section that comes twice":         {"---\n---\n## A\n\nx\n\n## A\n\ny\n", "---\n---\n## A\n\nz\n"},
		"a code fence that takes in the end": {"---\n---\n## A\n\n```\n\n## B\n", "---\n---\n## A\n\nz\n"},
	} {
		got, clean, err := records.Join(nil, []byte(pair[0]), []byte(pair[1]), func(_, ours, theirs string) (string, bool, error) {
			return ours + "|" + theirs, false, nil
		})

		if _, theirs, _ := strings.Cut(string(got), "|"); err != nil || clean || theirs == "" || !strings.HasSuffix(pair[1], theirs) {
			t.Errorf("%s: Join() = %q, %v, %v", name, got, clean, err)
		}
	}
}

// A heading that was given another name and a text that was changed under the old one are no conflict
// for who looks only at the lines.
func TestWhatGitJoinsByTheLinesIsNoConflict(t *testing.T) {
	renamed, changed := strings.Replace(whole, "## Notes", "## Remarks", 1), strings.Replace(whole, "old", "new", 1)

	got, clean, err := records.Join([]byte(whole), []byte(renamed), []byte(changed), func(base, _, _ string) (string, bool, error) {
		if base != whole {
			return "", false, nil
		}
		return strings.Replace(renamed, "old", "new", 1), true, nil
	})

	if err != nil || !clean || string(got) != strings.Replace(renamed, "old", "new", 1) {
		t.Errorf("Join() = %v, %v\n%s", clean, err, got)
	}
}
