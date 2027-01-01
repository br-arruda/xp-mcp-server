package config

import (
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/fuzztest"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// No target skips an input: the CI compares the tests that each system skipped.

func FuzzWhatThePersonWroteInTheConfigurationStays(f *testing.F) {
	for _, content := range []string{
		"", strings.TrimPrefix(example, "write it as in:\n"), "folder = \"~/records\" # mine",
		"[programs] # mine\r\n\r\n  git = '~/old/git' # why\r\ndeclined = [ ]\r\n[hooks]\r\n'~/records' = false\r\n",
		"[programs]\ngit = \"~/old/git\"\ndeclined = [\n  \"~/a\", # no\n]\n\n[hooks]\n\"~/other\" = false # not yet\n",
		"programs = { git = \"~/old/git\" }\nhooks.\"~/records\" = true\n",
	} {
		f.Add([]byte(content), "opt/git")
	}
	const file = "config.toml"
	root := "/"
	if system.Windows() {
		root = `C:\`
	}
	home := filepath.Join(root, "ana")
	f.Fuzz(func(t *testing.T, content []byte, name string) {
		fuzztest.Limit(t)
		before, err := parse(file, content, home)
		if err != nil {
			if !strings.HasPrefix(err.Error(), file+":") {
				t.Errorf("the refusal %q does not start with the file", err)
			}
			return
		}
		given := filepath.Join(root, name)
		declined := slices.Concat([]string{given}, before.Programs.Declined)
		written := withPrograms(content, map[string]string{"git": given}, []string{given})
		// As KeepPrograms and KeepHooks do, which write nothing when what they read again is not what was meant.
		if after, err := parse(file, written, home); err == nil && after.Programs.Kept["git"] == given && slices.Equal(after.Programs.Declined, declined) {
			before.Programs.Kept["git"] = given
			checkTheRest(t, before, after, content, written, "git", "declined")
			before = after
			content = written
		}
		folder := filepath.Join(home, "records")
		written = withHook(content, folder, home, true)
		if after, err := parse(file, written, home); err == nil && after.Hooks[folder] {
			before.Hooks[folder] = true
			checkTheRest(t, before, after, content, written, "false", "true")
		}
	})
}

// With a quote after it, the mark may be inside a value.
var commentAtTheEnd = regexp.MustCompile(`#[^"']*$`)

func checkTheRest(t *testing.T, before, after Config, content, written []byte, changed ...string) {
	t.Helper()
	before.Programs, after.Programs = program.Choice{Kept: before.Programs.Kept}, program.Choice{Kept: after.Programs.Kept}
	if before.folder != after.folder || before.DefaultOrganization != after.DefaultOrganization || !maps.Equal(before.remotes, after.remotes) || !maps.Equal(before.Hooks, after.Hooks) ||
		!maps.Equal(before.Programs.Kept, after.Programs.Kept) ||
		before.Editor.Program != after.Editor.Program || !slices.Equal(before.Editor.Args, after.Editor.Args) {
		t.Errorf("what is read is %+v, want %+v:\n%s", after, before, written)
	}
	left := strings.SplitAfter(string(written), "\n")
	for line := range strings.Lines(string(content)) {
		at := slices.IndexFunc(left, func(one string) bool { return strings.TrimRight(one, "\r\n") == strings.TrimRight(line, "\r\n") })
		if at >= 0 {
			left = left[at+1:]
		} else if !slices.ContainsFunc(changed, func(name string) bool { return strings.Contains(line, name) }) {
			t.Errorf("the line %q is gone from\n%s", line, written)
		} else if comment := commentAtTheEnd.FindString(strings.TrimRight(line, "\r\n")); !strings.Contains(string(written), comment) {
			t.Errorf("the comment %q is gone from\n%s", comment, written)
		}
	}
}
