package records_test

import (
	"maps"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

const storyByHand = `---
# asked by the support team
points: 3   # was 5
origin:   'Retry an upload'

status: in_progress  # since Monday
iteration: 6
reviewers: [ana,   rui]
started_on:
blocked: >-
  Uploads
  and downloads

# the store says which one
priority: low
started_by:
  # she knows it
  ana
---

#  Retry it 
Some text.

## acceptance criteria ##


- One  
- Two

## Notes
Kept.

` + "```\n## Findings\n```" + `

last line with no end`

func change(t *testing.T, path, content string, edits ...records.Edit) string {
	t.Helper()
	changed, err := read(t, sampleTree()).Change(path, []byte(content), edits...)
	if err != nil {
		t.Fatalf("Change() error = %v", err)
	}
	return string(changed)
}

func checkReplaced(t *testing.T, before, got, old, replacement string) {
	t.Helper()
	if strings.Count(before, old) != 1 {
		t.Fatalf("%q is not once in the file", old)
	}
	if want := strings.Replace(before, old, replacement, 1); got != want {
		t.Errorf("changed file =\n%q\nwant\n%q", got, want)
	}
}

func TestChangingAFieldChangesOnlyItsLines(t *testing.T) {
	cases := []struct {
		name             string
		edit             records.Edit
		old, replacement string
	}{
		{"keeping the comment beside it", records.SetField("status", "pending"), "status: in_progress  #", "status: pending  #"},
		{"a number", records.SetField("points", 8), "points: 3   #", "points: 8   #"},
		{"a text in quotes", records.SetField("origin", "Send it"), "origin:   'Retry an upload'", "origin:   Send it"},
		{"to a text that needs quotes", records.SetField("origin", "a: b"), "'Retry an upload'", "'a: b'"},
		{"an empty one", records.SetField("started_on", "K074"), "started_on:\n", "started_on: K074\n"},
		{"a block of lines", records.SetField("blocked", "Uploads"), ">-\n  Uploads\n  and downloads\n", "Uploads\n"},
		{"below a comment of its own", records.SetField("started_by", "rui"), "\n  ana\n", "\n  rui\n"},
		{"adding one", records.SetField("closed_at", "2026-12-16"), "  ana\n---\n", "  ana\nclosed_at: 2026-12-16\n---\n"},
		{"the title", records.SetTitle("Send\nit #1"), "#  Retry it \n", "# Send<br>it #1\n"},
		{"removing one", records.RemoveField("points"), "points: 3   # was 5\n", ""},
		{"removing a block of lines", records.RemoveField("blocked"), "blocked: >-\n  Uploads\n  and downloads\n", ""},
		{"removing the last", records.RemoveField("started_by"), "started_by:\n  # she knows it\n  ana\n", ""},
		{"removing one that is absent", records.RemoveField("closed_at"), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := change(t, storyPath, storyByHand, c.edit)
			if c.old == "" {
				c.old, c.replacement = storyByHand, storyByHand
			}
			checkReplaced(t, storyByHand, got, c.old, c.replacement)

			windows := change(t, storyPath, string(withWindowsLineEnds(storyByHand)), c.edit)
			if want := string(withWindowsLineEnds(got)); windows != want {
				t.Errorf("with Windows line ends =\n%q\nwant\n%q", windows, want)
			}
		})
	}
}

func TestATextBesideACommentIsQuotedSoThatTheCommentDoesNotCutIt(t *testing.T) {
	before := strings.Replace(storyFile, "origin: K074", `origin: "uploads" # for now`, 1)

	checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "downloads")), `"uploads"`, "'downloads'")
}

func TestATextInQuotesOnSeveralLinesIsReplacedWholeAndNotTheCommentBelow(t *testing.T) {
	for _, old := range []string{"\"one \\\"\n  # two\"", "'it''s\n  # two'"} {
		before := strings.Replace(storyFile, "origin: K074\n", "origin: "+old+"\n  # it's a comment\n", 1)

		checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "downloads")), old, "downloads")
		checkReplaced(t, before, change(t, storyPath, before, records.RemoveField("origin")), "origin: "+old+"\n", "")
	}
}

func TestAFieldEndsWhereItsLastLineEnds(t *testing.T) {
	origin := "origin: |\n  Uploads\n\n  # not a comment\n"
	before := strings.Replace(storyFile, "origin: K074\n", origin+"\n# a comment\n", 1)
	checkReplaced(t, before, change(t, storyPath, before, records.RemoveField("origin")), origin, "")

	storage := "storage:\n  decisions:\n    storage: local\n    path: |\n      a\n      # b\n"
	before = "---\n" + storage + "# a comment\nlanguage:\n  mode: user\n  # below\n---\n"
	checkReplaced(t, before, change(t, projectPath, before, records.RemoveField("storage")), storage, "")
	checkReplaced(t, before, change(t, projectPath, before, records.RemoveField("language")), "language:\n  mode: user\n", "")

	sections := "sections: {findings: çãéçãé, uncertainties: \"a\n  # b\"}\n"
	before = "---\n" + sections + "# a comment\n---\n"
	checkReplaced(t, before, change(t, projectPath, before, records.RemoveField("sections")), sections, "")
}

func TestAccentsDoNotMoveTheCommentBesideAText(t *testing.T) {
	before := strings.Replace(storyFile, "origin: K074", `origin: "çãé # 1"  # não é`, 1)

	checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "ü")), `"çãé # 1"`, "'ü'")
}

func TestACommentThatTheTextRepeatsStaysAsItIs(t *testing.T) {
	before := strings.Replace(storyFile, "origin: K074", `origin: "a # b"  # b`, 1)

	checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "c")), `"a # b"`, "'c'")
}

func TestACommentBesideTheNameStaysWhenTheValueBelowRepeatsIt(t *testing.T) {
	before := strings.Replace(storyFile, "origin: K074", "origin: # a\n  'b # a'", 1)

	checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "c")), "'b # a'", "c")
}

func TestATextThatACommentCutIsReplacedWhole(t *testing.T) {
	before := strings.Replace(storyFile, "origin: K074", "origin: closes # 12", 1)

	checkReplaced(t, before, change(t, storyPath, before, records.SetField("origin", "downloads")), "closes # 12", "downloads")
}

func TestAChangedTitleOfAnyCharactersSurvives(t *testing.T) {
	for _, title := range hostileTitles {
		tree := sampleTree()
		tree[storyPath] = &fstest.MapFile{Data: []byte(change(t, storyPath, storyFile, records.SetTitle(title)))}

		if got := readWithoutProblems(t, tree).Iterations[0].Items[0].Title; got != asATitle(title) {
			t.Errorf("title = %q, want %q", got, asATitle(title))
		}
	}
}

func TestSettingsAreChangedByGroup(t *testing.T) {
	before := "---\n# how we write\nlanguage:\n  mode: user\n# where\nstorage:\n  spikes: {storage: local, path: a/}\n---\nNotes\n"

	got := change(t, projectPath, before, records.SetField("language", records.Language{Mode: "fixed", Language: "Portuguese"}))
	checkReplaced(t, before, got, "  mode: user\n", "  mode: fixed\n  language: Portuguese\n")

	got = change(t, projectPath, before, records.SetField("sections", map[string]string{"findings": "Descobertas"}))
	checkReplaced(t, before, got, "path: a/}\n", "path: a/}\nsections:\n  findings: Descobertas\n")
}

func TestChangingASectionChangesOnlyItsText(t *testing.T) {
	cases := []struct {
		name, path, before, section, text, old, replacement string
	}{
		{
			"keeping the empty lines around it", storyPath, storyByHand, "acceptance_criteria", "\n- [ ] Three\n\n### More\n",
			"- One  \n- Two\n", "- [ ] Three\n\n### More\n",
		},
		{
			"that is the last, in a file with no end of line", spikePath, strings.TrimSuffix(spikeFile, "\n"), "findings", "Yes.\nIt is.",
			"It is not.", "Yes.\nIt is.",
		},
		{
			"that is empty", spikePath, strings.Replace(strings.Replace(spikeFile, "done", "pending", 1), "It is not.\n", "", 1), "findings", "Yes.",
			"## Findings\n\n", "## Findings\n\nYes.\n",
		},
		{
			"that is empty with another after it", spikePath,
			strings.Replace(spikeFile, "Is a confirmation lost when the line falls?\n\n", "", 1), "uncertainties", "One",
			"## Uncertainties\n\n", "## Uncertainties\n\nOne\n\n",
		},
		{
			"that is empty with another after it, in a file with no end of line", spikePath,
			strings.TrimSuffix(strings.Replace(spikeFile, "Is a confirmation lost when the line falls?\n\n", "", 1), "\n"), "uncertainties", "One",
			"## Uncertainties\n\n", "## Uncertainties\n\nOne\n\n",
		},
		{
			"that is absent", spikePath, "---\nstatus: pending\npriority: high\ntime_box: 2h\n---\n# a\n## Uncertainties\nOne", "findings", "Yes.",
			"\nOne", "\nOne\n\n## Findings\n\nYes.\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := change(t, c.path, c.before, records.SetSection(c.section, c.text))
			checkReplaced(t, c.before, got, c.old, c.replacement)

			windows := change(t, c.path, string(withWindowsLineEnds(c.before)), records.SetSection(c.section, c.text))
			if want := string(withWindowsLineEnds(got)); windows != want {
				t.Errorf("with Windows line ends =\n%q\nwant\n%q", windows, want)
			}
		})
	}
}

func TestSeveralEditsAreJudgedTogether(t *testing.T) {
	before := strings.Replace(strings.Replace(spikeFile, "status: done", "status: in_progress", 1), "\n## Findings\n\nIt is not.\n", "", 1)
	project := read(t, sampleTree())

	if _, err := project.Change(spikePath, []byte(before), records.SetField("status", "done")); err == nil ||
		!strings.Contains(err.Error(), `"## Findings" is missing`) {
		t.Errorf("Change() error = %v, want one that asks for the findings", err)
	}
	got := change(t, spikePath, before, records.SetField("status", "done"), records.SetSection("findings", "It is not."))
	if got != spikeFile {
		t.Errorf("changed file =\n%s\nwant\n%s", got, spikeFile)
	}
}

func TestAChangeThatWouldBreakTheRecordIsRefused(t *testing.T) {
	cases := []struct {
		name, before string
		edit         records.Edit
		says         string
	}{
		{"a status that does not exist", storyFile, records.SetField("status", "doing"), "pending, in_progress, done, discarded or deleted"},
		{"an empty title", storyFile, records.SetTitle(""), "the story has no title"},
		{"a needed field removed", storyFile, records.RemoveField("status"), `"status" is missing`},
		{"a field that a story does not have", storyFile, records.SetField("time_box", "2h"), `no field "time_box"`},
		{"a heading in a section", storyFile, records.SetSection("acceptance_criteria", "a\n## b"), "heading of level 2"},
		{"a fence that does not close", storyFile, records.SetSection("acceptance_criteria", "a\n```\nb"), "does not close"},
		{"a section that a story does not have", storyFile, records.SetSection("findings", "a"), `no section "findings"`},
		{"a file that does not parse", "---\norigin: a: b\n---\n# a\n", records.SetTitle("a"), storyPath + ":2: "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			changed, err := read(t, sampleTree()).Change(storyPath, []byte(c.before), c.edit)

			if err == nil || !strings.Contains(err.Error(), c.says) || changed != nil {
				t.Errorf("Change() = %s, %v, want an error with %q", changed, err, c.says)
			}
		})
	}
}

func TestATextGoesBelowATitleThatEndsInACarriageReturnAlone(t *testing.T) {
	const fields = "---\nstatus: pending\n---\n# a\r"

	if got, want := change(t, "sample/stories/S067.md", fields, records.SetBody("Some text.\n")), fields+"\nSome text.\n"; got != want {
		t.Errorf("the file is %q, want %q", got, want)
	}
}

func TestAFieldWrittenAsAQuestionWithNoAnswerIsReplacedAndTakenOut(t *testing.T) {
	const before = "---\nstatus: pending\n"
	content := before + "tags:\n  ? cli\n# mine\n---\n# a\n"

	if got, want := change(t, "sample/stories/S067.md", content, records.SetField("tags", []string{"docs"})), before+"tags: [docs]\n# mine\n---\n# a\n"; got != want {
		t.Errorf("the file is %q, want %q", got, want)
	}
	if got, want := change(t, "sample/stories/S067.md", content, records.RemoveField("tags")), before+"# mine\n---\n# a\n"; got != want {
		t.Errorf("the file is %q, want %q", got, want)
	}
}

func TestAChangeKeepsTheCommentsBelowABlockOfText(t *testing.T) {
	for given, want := range map[string]string{
		"origin: >-\n  old\n# one\n  # two\n":            "origin: new\n# one\n  # two\n",
		"origin: |\n  old\n # one\n":                     "origin: new\n # one\n",
		"origin: |\n  old\n\n  # of the text\n\n# one\n": "origin: new\n\n# one\n",
		"origin: |2\n    old\n  # of the text\n # one\n": "origin: new\n # one\n",
		"origin:\n >\n \n#\n #one\n":                     "origin:\n new\n \n#\n #one\n",
		"origin: &a |2\n    old\n  more\n # one\n":       "origin: new\n # one\n",
		"origin: !!str >2-\n    old\n  more\n":           "origin: new\n",
	} {
		before := "---\n" + given + "priority: low\n---\n# a\n"
		got := change(t, "sample/stories/S067.md", before, records.SetField("origin", "new"))
		if want := "---\n" + want + "priority: low\n---\n# a\n"; got != want {
			t.Errorf("%q with another origin is %q, want %q", before, got, want)
		}
		without := strings.NewReplacer("origin: new\n", "", "origin:\n new\n", "").Replace("---\n" + want + "priority: low\n---\n# a\n")
		if got := change(t, "sample/stories/S067.md", before, records.RemoveField("origin")); got != without {
			t.Errorf("%q with no origin is %q, want %q", before, got, without)
		}
	}
}

func TestAGroupThatEndsInABlockOfTextGoesAwayWhole(t *testing.T) {
	const above, below = "---\nmodel: 5\n", "# mine\nrepository: github.com/acme/app\n---\n"
	for _, group := range []string{
		"  mode: fixed\n  ? language\n  : |2\n      old\n    more\n",
		"  mode: fixed\n  ? language\n  : |\n    old\n    more\n",
		"  ? language\n  : |2\n      old\n    more\n",
		"  mode: fixed\n  language: |2\n      old\n    more\n",
		"  - a\n  - |2\n      old\n    more\n",
		"- a\n- |2\n    old\n  more\n",
		"  mode: fixed\n  language: !!str # |3\n  |2\n      old\n    more\n",
		"  mode: fixed\n  language: &a\n\n  >\n",
	} {
		for _, start := range []string{"language:\n", "language: &main\n", "language: !!any # |\n\n  &main\n"} {
			checkTheGroupGoesAway(t, above, start+group, below)
		}
	}
}

func checkTheGroupGoesAway(t *testing.T, above, group, below string) {
	t.Helper()
	before := above + group + below
	if got := change(t, projectPath, before, records.RemoveField("language")); got != above+below {
		t.Errorf("%q with no language is %q, want %q", before, got, above+below)
	}
	got := change(t, projectPath, before, records.SetField("language", records.Language{Mode: "fixed", Language: "new"}))
	if !strings.HasPrefix(got, above+"language:\n") || !strings.HasSuffix(got, "language: new\n"+below) {
		t.Errorf("%q with another language is %q, want nothing of the text", before, got)
	}
}

func TestATextThatIsNotUTF8IsRefusedAndNotWrittenAsAnotherText(t *testing.T) {
	project := read(t, sampleTree())

	for _, title := range []string{"caf\xe9", "caf\xe9\nand more"} {
		changed, err := project.Change("sample/stories/S066.md", []byte(storyFile), records.SetTitle(title))
		if err == nil || !strings.Contains(err.Error(), "the title") || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("Change() to %q = %q, %v, want a refusal that names the field", title, changed, err)
		}
	}
	for name, value := range map[string]any{
		"sections": map[string]string{"findings": "caf\xe9"}, "language": records.Language{Mode: "fixed", Language: "caf\xe9"},
		"storage": map[string]records.Destination{"spikes": {Storage: "repository", Path: "caf\xe9/"}},
	} {
		changed, err := project.Change(projectPath, []byte(projectFile), records.SetField(name, value))
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(name)) || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("Change() of %s = %q, %v, want a refusal that names the field", name, changed, err)
		}
	}
}

func TestAChangeOfAGroupKeepsTheCommentsInsideIt(t *testing.T) {
	storage := func(more map[string]records.Destination) map[string]records.Destination {
		all := map[string]records.Destination{"spikes": {Storage: "local"}}
		maps.Copy(all, more)
		return all
	}
	rules := map[string]records.Destination{"contracts": {Storage: "local", Path: "rules"}}
	fixed, user := records.Language{Mode: "fixed", Language: "Portuguese"}, records.Language{Mode: "user"}
	for _, c := range []struct {
		name, group string
		value       any
		given, want string
	}{
		{"an entry is added", "storage", storage(rules),
			"storage:\n  # mine\n  spikes:\n    storage: local\n",
			"storage:\n  contracts:\n    storage: local\n    path: rules\n  # mine\n  spikes:\n    storage: local\n"},
		{"another entry changes", "storage", storage(rules),
			"storage: # where\n  # one\n  # two\n  contracts: # a\n    # deep\n    storage: local # b\n    path: 'old' # c\n  # three\n  spikes:\n    storage: local # d\n",
			"storage: # where\n  # one\n  # two\n  contracts: # a\n    # deep\n    storage: local # b\n    path: 'rules' # c\n  # three\n  spikes:\n    storage: local # d\n"},
		{"the entry above is taken out", "storage", storage(nil),
			"storage:\n  # one\n  contracts: # gone\n    # deep\n    storage: local # gone\n    path: rules\n  # two\n  spikes:\n    storage: local\n",
			"storage:\n  # one\n  # deep\n  # two\n  spikes:\n    storage: local\n"},
		{"the last entry is taken out", "language", user,
			"language:\n  # one\n  mode: fixed # two\n  # three\n  language: English\n",
			"language:\n  # one\n  mode: user # two\n  # three\n"},
		{"the group is on one line", "language", fixed,
			"language: {mode: user} # mine\n",
			"language: # mine\n  mode: fixed\n  language: Portuguese\n"},
		{"the group is in braces on several lines", "language", fixed,
			"language: {mode: fixed, # one\n  # two\n  language: English}\n",
			"language:\n  mode: fixed # one\n  # two\n  language: Portuguese\n"},
		{"a value is below its name", "language", user,
			"language:\n  mode: # one\n    # two\n    fixed # one\n",
			"language:\n  # one\n  # two\n  mode: user # one\n"},
		{"a comment is beside the mark of a block of text", "language", fixed,
			"language:\n  mode: fixed\n  language: | # one\n    English\n",
			"language:\n  mode: fixed\n  # one\n  language: Portuguese\n"},
		{"a text becomes a block", "language", records.Language{Mode: "fixed", Language: "English\nSpanish"},
			"language:\n  mode: fixed\n  # one\n  language: 'English' # two\n",
			"language:\n  mode: fixed\n  # one\n  # two\n  language: |-\n    English\n    Spanish\n"},
		{"a text with no quotes becomes a block", "language", records.Language{Mode: "fixed", Language: "C\nD"},
			"language:\n  mode: fixed\n  language: C # 7\n",
			"language:\n  mode: fixed\n  language: |-\n    C\n    D\n"},
		{"a comment is as the text", "language", records.Language{Mode: "fixed", Language: "a # b"},
			"language:\n  mode: fixed\n  language: 'a # b' # b\n",
			"language:\n  mode: fixed\n  language: 'a # b' # b\n"},
		{"the comment was part of a text with no quotes", "language", fixed,
			"language:\n  mode: fixed\n  language: C # 7\n",
			"language:\n  mode: fixed\n  language: Portuguese\n"},
		{"a line of a text looks as a comment", "language", fixed,
			"language:\n  mode: fixed\n  language: |\n    a\n    # b\n",
			"language:\n  mode: fixed\n  language: Portuguese\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			const above, below = "---\n# far above\n\n# above\n", "  # below\nworktrees: used # yes\n---\nNotes\n"
			before := above + c.given + below
			got := change(t, projectPath, before, records.SetField(c.group, c.value))
			if want := above + c.want + below; got != want {
				t.Errorf("changed file =\n%s\nwant\n%s", got, want)
			}
			if again := change(t, projectPath, got, records.SetField(c.group, c.value)); again != got {
				t.Errorf("the same change again =\n%s\nwant\n%s", again, got)
			}
			windows := change(t, projectPath, string(withWindowsLineEnds(before)), records.SetField(c.group, c.value))
			if want := string(withWindowsLineEnds(got)); windows != want {
				t.Errorf("with Windows line ends =\n%q\nwant\n%q", windows, want)
			}
		})
	}
}

func TestAChangeOfAGroupLeavesWhatIsAroundItAsItIs(t *testing.T) {
	user := records.Language{Mode: "user"}
	for given, want := range map[string]string{
		"\n# far above\n\nlanguage:\n  mode: fixed\n":                                          "\n# far above\n\nlanguage:\n  mode: user\n",
		"repository: \"a\n  # b\"\nlanguage: # mine\n  mode: fixed\n":                          "repository: \"a\n  # b\"\nlanguage: # mine\n  mode: user\n",
		"language:\n  # one\n\n  # two\n\n\n# three\n\n  mode: fixed\n\n# below\n":             "language:\n  # one\n  # two\n  # three\n  mode: user\n\n# below\n",
		"repository: &a user\nlanguage:\n  # with a reference, which YAML reads\n  mode: *a\n": "repository: &a user\nlanguage:\n  mode: user\n",
	} {
		before := "---\n" + given + "---\n"
		if got := change(t, projectPath, before, records.SetField("language", user)); got != "---\n"+want+"---\n" {
			t.Errorf("%q with another language is %q, want %q", before, got, "---\n"+want+"---\n")
		}
	}
}
