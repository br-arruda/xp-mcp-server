package records_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/br-arruda/xp-mcp-server/internal/fuzztest"
	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// No target skips an input: the CI compares the tests that each system skipped.

func sampleProject(f *testing.F) records.Project {
	project, err := records.Read(sampleTree(), "sample")
	if err != nil {
		f.Fatal(err)
	}
	return project
}

func FuzzTheFieldsOfARecord(f *testing.F) {
	project := sampleProject(f)
	files := []string{"sample/stories/S066.md", "sample/spikes/K074/README.md", "sample/bugs/B112.md", "sample/stories/S067.md", "sample/iterations/06.md", "sample/project.md"}
	// The fields where a person writes any text.
	names := map[string][]string{"sample/iterations/06.md": {"reason"}, "sample/project.md": {"repository"}}
	for _, file := range files[:4] {
		names[file] = []string{"origin", "blocked"}
	}
	for n, content := range []string{storyFile, spikeFile, storyByHand, titleAlone("origin: a # why\n"), iterationFile, projectFile} {
		f.Add([]byte(content), uint8(n), "Retry: an upload # that 'was' cut")
	}
	f.Add([]byte("---\n#\n: \n ''\n: \n \norigin:\n >\n \n#\n #ich one\npriority: low\nstarted_by:\n  # she knows it\n  ana\n---"), uint8(6), "new")
	f.Fuzz(func(t *testing.T, content []byte, kind uint8, given string) {
		fuzztest.Limit(t)
		file := files[int(kind)%len(files)]
		for _, problem := range project.ProblemsWith(file, content) {
			if problem.Line < 0 || problem.Line > max(1, len(strings.SplitAfter(string(content), "\n"))) {
				t.Errorf("the problem %v is on no line of the file", problem)
			}
		}
		body, err := project.Body(file, content)
		if err != nil {
			return
		}
		if !strings.HasSuffix(string(content), body) {
			t.Errorf("the text %q is not the end of the file", body)
		}
		if same, err := project.Change(file, content, records.SetBody(body)); body != "" && (err != nil || string(same) != string(content)) {
			t.Errorf("the same text written again gives %q, %v", same, err)
		}
		name := names[file][int(kind)/len(files)%len(names[file])]
		changed, err := project.Change(file, content, records.SetField(name, given))
		if err != nil {
			return
		}
		if after, err := project.Body(file, changed); err != nil || after != body {
			t.Errorf("the new %s changed the text to %q, %v:\n%s", name, after, err, changed)
		}
		item := project.ItemWith(records.Item{Path: file}, changed)
		reason := ""
		for _, field := range records.FieldsChanged(file, changed, []byte("---\nother: a\n---\n")) {
			if field.Name == "reason" {
				reason = field.Before
			}
		}
		read := map[string]string{"reason": reason, "origin": item.Origin, "blocked": item.Blocked}
		if got, isRead := read[name]; isRead && got != given && strings.TrimSpace(given) != "" {
			t.Errorf("the %s %q is read back as %q:\n%s", name, given, got, changed)
		}
		for _, change := range records.FieldsChanged(file, content, changed) {
			if change.Name != name {
				t.Errorf("the new %s changed the field %q:\n%s", name, change.Name, changed)
			}
		}
		header := strings.TrimSuffix(string(content), body)
		hasMark := mayHoldAMark(header, name)
		for line := range strings.Lines(header) {
			if comment := strings.TrimSpace(line); strings.HasPrefix(comment, "#") && !hasMark && !strings.Contains(string(changed), comment) {
				t.Errorf("the new %s took the comment %q away:\n%s", name, comment, changed)
			}
		}
	})
}

// mayHoldAMark tells whether a line that starts with # may be of the value of the field, as a line of a text or inside a group.
// It is given the header alone, because the library reads ahead and refuses it for a character that only the text below has.
func mayHoldAMark(header, name string) bool {
	var file yaml.Node
	if err := yaml.NewDecoder(strings.NewReader(header)).Decode(&file); err != nil || len(file.Content) == 0 {
		return false
	}
	fields := file.Content[0].Content
	for n := 0; n+1 < len(fields); n += 2 {
		if fields[n].Value == name && (fields[n+1].Kind != yaml.ScalarNode || strings.Contains(fields[n+1].Value, "#")) {
			return true
		}
	}
	return false
}

func FuzzTheTitleOfARecord(f *testing.F) {
	project := sampleProject(f)
	const file = "sample/stories/S066.md"
	for _, content := range []string{storyFile, storyByHand, titleAlone(""), "---\nstatus: pending\n---\nNo title\n", "---\nstatus: pending\n---"} {
		for _, title := range append(slices.Clone(hostileTitles), "a <br> b", "#", "") {
			f.Add([]byte(content), title)
		}
	}
	f.Fuzz(func(t *testing.T, content []byte, given string) {
		fuzztest.Limit(t)
		changed, err := project.Change(file, content, records.SetTitle(given))
		if err != nil {
			return
		}
		want := strings.NewReplacer("\r\n", "\n", "\r", "\n", "<br>", "\n").Replace(strings.Trim(given, " \t\r\n"))
		if got := project.ItemWith(records.Item{Path: file}, changed).Title; want != "" && got != want {
			t.Errorf("the title %q is read back as %q:\n%s", given, got, changed)
		}
		before, _ := project.Body(file, content)
		if after, err := project.Body(file, changed); err != nil || after != before {
			t.Errorf("the title %q changed the text from %q to %q, %v", given, before, after, err)
		}
		for _, change := range records.FieldsChanged(file, content, changed) {
			if change.Name != "title" {
				t.Errorf("the title %q changed the field %q:\n%s", given, change.Name, changed)
			}
		}
	})
}

func FuzzTheSectionsOfARecord(f *testing.F) {
	project := sampleProject(f)
	const file = "sample/stories/S066.md"
	for _, text := range []string{"It is done.", "- One\n- [x] (client, 2026-12-17) Two\n", "[ ] One\n[x] Two", "```\n## Not a section\n```", "### Below\n\ntext", "<!-- a\n\n## b\n-->",
		"- One\n-\t\tThe token is refused", " *\t   One\n   more", "1.\n\t\t  The rest", "1.\n\t1.\n\t  The rest", "-\rOne -\t\tTwo", "-\t  1\n  ", "-     (client)1.\r\r\n(client)(client)-",
		"- One\n  - [ ] Two\n- Three", "One - two\nthree - four", "\t-\t-\rOne -\rTwo",
		"- One\n  - [ ] Two\n  - [x] Three\n- [x] Four", "[ ]\nOne\n[x]\n(client) Two", "-     [ ] One\nMore:\n  - [ ] Two"} {
		f.Add([]byte(storyFile), text)
		f.Add([]byte(storyByHand), text)
		f.Add(withWindowsLineEnds(storyFile), text)
	}
	f.Fuzz(func(t *testing.T, content []byte, given string) {
		fuzztest.Limit(t)
		before, isRead := project.Sections(file, content)
		if !isRead {
			return
		}
		for _, name := range []string{"result", "acceptance_criteria"} {
			changed, err := project.Change(file, content, records.SetSection(name, given))
			if err != nil {
				// A write that loses a part of the text is refused too, as a text that cannot be there.
				if asPlainText.MatchString(given) && len(project.ProblemsWith(file, content)) == 0 {
					t.Errorf("the section %s given as %q is refused: %v", name, given, err)
				}
				continue
			}
			after, _ := project.Sections(file, changed)
			isOther := func(s records.Section) bool { return s.Name != name }
			if got, want := others(after, isOther), others(before, isOther); !slices.Equal(got, want) {
				t.Errorf("the section %s changed another, from %q to %q", name, want, got)
			}
			if fields := records.FieldsChanged(file, content, changed); len(fields) > 0 {
				t.Errorf("the section %s changed the fields %v", name, fields)
			}
			at := slices.IndexFunc(after, func(s records.Section) bool { return s.Name == name })
			if at < 0 {
				if strings.TrimSpace(given) != "" {
					t.Errorf("the section %s has nothing of %q:\n%s", name, given, changed)
				}
				continue
			}
			isSame := slices.Equal(strings.Fields(after[at].Text), strings.Fields(given))
			if name == "acceptance_criteria" {
				isSame = isWithBoxes(given, after[at].Text)
				checkTheCriteriaStay(t, given)
			}
			if !isSame {
				t.Errorf("the section %s given as %q is read back as %q", name, given, after[at].Text)
			}
			// A line that ended in more than one \r may end in fewer.
			visible := func(text []byte) string { return strings.ReplaceAll(string(text), "\r", "") }
			if again, err := project.Change(file, changed, records.SetSection(name, after[at].Text)); err != nil || visible(again) != visible(changed) {
				t.Errorf("the section %s as it was read, written again, gives %v\n%q\nwant\n%q", name, err, again, changed)
			}
		}
	})
}

// Words and lists, with nothing that is a heading or a block that does not close.
var asPlainText = regexp.MustCompile(`^(?:(?:(?:[-*+]|\d\.)[ \t]+)?\pL[\pL\pN ,.\t]*(?:\n|$))+$`)

// isWithBoxes tells whether the text has what was given, and more only the boxes that xp writes, and what makes a list of
// a text that has none.
func isWithBoxes(given, written string) bool {
	isList := isMadeAList(given, written)
	given, written = strings.Join(strings.Fields(given), ""), strings.Join(strings.Fields(written), "")
	added := []string{"[]"}
	if isList {
		added = append(added, "-")
	}
	for _, mark := range added {
		if strings.Count(written, mark) < strings.Count(given, mark) {
			return false
		}
		given, written = strings.ReplaceAll(given, mark, ""), strings.ReplaceAll(written, mark, "")
	}
	return given == written
}

func others(sections []records.Section, isOther func(records.Section) bool) (found []records.Section) {
	for _, section := range sections {
		if isOther(section) {
			// Those at the very end of the file become a part of the end of a line, once another section comes after them.
			section.Text = strings.TrimRight(section.Text, "\r")
			found = append(found, section)
		}
	}
	return found
}

func FuzzTheJoinOfARecord(f *testing.F) {
	project := sampleProject(f)
	one := strings.Replace(storyFile, "status: in_progress", "status: done", 1)
	other := strings.Replace(storyFile, "Nothing yet.", "Something.\n\n## Result\n\nIt is done.", 1)
	f.Add([]byte(storyFile), []byte(one), []byte(other))
	f.Add([]byte(storyFile), withWindowsLineEnds(one), []byte(other))
	f.Add([]byte(storyByHand), []byte(whole), []byte(storyByHand))
	f.Add([]byte(titleAlone("")), []byte(titleAlone("origin: b\r\n")+"\nMore"), []byte(titleAlone("")+"\nText\n"))
	f.Add([]byte(""), []byte(spikeFile), []byte(whole))
	f.Fuzz(func(t *testing.T, base, ours, theirs []byte) {
		fuzztest.Limit(t)
		join := func(base, ours, theirs []byte) (string, bool) {
			joined, clean, err := records.Join(base, ours, theirs, byWhoChanged)
			if err != nil {
				t.Fatal(err)
			}
			return string(joined), clean
		}
		joined, clean := join(base, ours, theirs)
		const file = "sample/stories/S066.md"
		one, isOneRead := project.Sections(file, ours)
		other, isOtherRead := project.Sections(file, theirs)
		if all, isRead := project.Sections(file, []byte(joined)); clean && isRead && isOneRead && isOtherRead {
			for _, section := range all {
				if !slices.Contains(slices.Concat(one, other), section) {
					t.Errorf("the section %q of the join is of no side:\n%q\n%q", section, ours, theirs)
				}
			}
		}
		isBroken := func(content []byte) bool {
			return len(content) > 0 && len(project.ProblemsWith(file, content)) > 0
		}
		// The two sides of a broken record are joined by its lines.
		if _, cleanThere := join(base, theirs, ours); clean != cleanThere && !slices.ContainsFunc([][]byte{base, ours, theirs}, isBroken) {
			t.Errorf("the join is clean for one side, %v, and not for the other, %v", clean, cleanThere)
		}
		if got, clean := join(base, ours, ours); !clean || got != string(ours) {
			t.Errorf("what both sides changed alike joins as %q, %v, want %q", got, clean, ours)
		}
		// The date that a side does not have is written by the join.
		if len(base) == 0 || len(ours) == 0 || strings.Contains(string(base)+string(ours), "ed_at:") {
			return
		}
		for _, sides := range [][2][]byte{{ours, base}, {base, ours}} {
			if got, clean := join(base, sides[0], sides[1]); !clean || got != string(ours) {
				t.Errorf("what one side alone changed joins as %q, %v, want %q", got, clean, ours)
			}
		}
	})
}

// byWhoChanged stands for git where only one side changed the text, and elsewhere is as marked.
func byWhoChanged(base, ours, theirs string) (string, bool, error) {
	switch {
	case ours == theirs || base == theirs:
		return ours, true, nil
	case base == ours:
		return theirs, true, nil
	}
	return marked(base, ours, theirs)
}
