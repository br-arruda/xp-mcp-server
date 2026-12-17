package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheAnswerAboutTheHooksIsKeptByRepositoryAndTheRestStaysAsItWasWritten(t *testing.T) {
	const mine = "# mine\nremote = \"/b\" # there\n\n[programs]\ngit = \"/a/git\"\n"
	for name, test := range map[string]struct{ before, after string }{
		"no file":  {"", "[hooks]\n\"/records\" = true\n"},
		"no table": {mine, mine + "\n[hooks]\n\"/records\" = true\n"},
		"another repository": {
			"[hooks]\n\"/other\" = false # no\n\n" + mine[strings.Index(mine, "[programs]"):],
			"[hooks]\n\"/records\" = true\n\"/other\" = false # no\n\n" + mine[strings.Index(mine, "[programs]"):],
		},
		"another answer":       {"[hooks]\n'/records/' = false # no\n", "[hooks]\n'/records/' = true # no\n"},
		"the answer was there": {"[hooks]\n\"/records\"=true", "[hooks]\n\"/records\"=true"},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			if test.before != "" {
				writeConfig(t, filepath.Join(home, ".config"), test.before)
			}

			for range 2 {
				if err := config.KeepHooks(home, "/records", true); err != nil {
					t.Fatal(err)
				}
				if got := contentOf(t, filepath.Join(home, ".config/xp/config.toml")); got != test.after {
					t.Errorf("the file is\n%q\nwant\n%q", got, test.after)
				}
			}
			if accepted, answered := read(t, home).Hooks["/records"]; !accepted || !answered {
				t.Errorf("Read() answers %v and %v, want the answer", accepted, answered)
			}
		})
	}
}

func TestAnAnswerAboutTheHooksOfAFolderOfTheHomeIsFoundAndChanged(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "[hooks]\n\"~/records\" = true\n")

	if err := config.KeepHooks(home, filepath.Join(home, "records"), false); err != nil {
		t.Fatal(err)
	}

	if got, want := contentOf(t, path), "[hooks]\n\"~/records\" = false\n"; got != want {
		t.Errorf("the file is %q, want %q", got, want)
	}
}

func TestAWrongTableOfHooksIsRefusedAndOneWrittenInAnotherWayIsNotGuessed(t *testing.T) {
	for content, says := range map[string]string{
		"[hooks]\n\"/records\" = \"yes\"\n":                     "config.toml:2: ",
		"[hooks]\n\"records\" = true\n":                         `the folder "records" is relative`,
		"[hooks]\n\"/records\" = true\n\"/records/\" = false\n": "/records has two answers",
		"hooks = { \"/records\" = false }\n":                    "write it yourself in ",
	} {
		home := gittest.IsolateOnANewHost(t)
		path := writeConfig(t, filepath.Join(home, ".config"), content)

		err := config.KeepHooks(home, "/records", true)

		if err == nil || !strings.Contains(err.Error(), says) || contentOf(t, path) != content {
			t.Errorf("KeepHooks() over %q error = %v, and the file is %q; want %q and no change", content, err, contentOf(t, path), says)
		}
	}
}
