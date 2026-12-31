package config_test

import (
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestTheAnswerAboutTheHooksIsKeptByRepositoryAndTheRestStaysAsItWasWritten(t *testing.T) {
	const mine = "# mine\nfolder = \"~/b\" # there\n\n[programs]\ngit = \"/a/git\"\n"
	// What xp writes is the folder as the system names it.
	written := strconv.Quote(gittest.Whole("/records")) + " = true\n"
	for name, test := range map[string]struct{ before, after string }{
		"no file":  {"", "[hooks]\n" + written},
		"no table": {mine, mine + "\n[hooks]\n" + written},
		"another repository": {
			"[hooks]\n\"/other\" = false # no\n\n" + mine[strings.Index(mine, "[programs]"):],
			"[hooks]\n" + written + "\"/other\" = false # no\n\n" + mine[strings.Index(mine, "[programs]"):],
		},
		"another answer":       {"[hooks]\n'/records/' = false # no\n", "[hooks]\n'/records/' = true # no\n"},
		"the answer was there": {"[hooks]\n\"/records\"=true", "[hooks]\n\"/records\"=true"},
	} {
		t.Run(name, func(t *testing.T) {
			home := gittest.IsolateOnANewHost(t)
			if test.before != "" {
				writeConfig(t, filepath.Join(home, ".config"), onThisSystem(test.before))
			}

			for range 2 {
				if err := config.KeepHooks(home, gittest.Whole("/records"), true); err != nil {
					t.Fatal(err)
				}
				if got, want := contentOf(t, filepath.Join(home, ".config/xp/config.toml")), onThisSystem(test.after); got != want {
					t.Errorf("the file is\n%q\nwant\n%q", got, want)
				}
			}
			if accepted, answered := read(t, home).Hooks[gittest.Whole("/records")]; !accepted || !answered {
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
		"[hooks]\n\"/records\" = true\n\"/records/\" = false\n": gittest.Whole("/records") + " has two answers",
		"hooks = { \"/records\" = false }\n":                    "write it yourself in ",
	} {
		home := gittest.IsolateOnANewHost(t)
		content = onThisSystem(content)
		path := writeConfig(t, filepath.Join(home, ".config"), content)

		err := config.KeepHooks(home, gittest.Whole("/records"), true)

		if err == nil || !strings.Contains(err.Error(), says) || contentOf(t, path) != content {
			t.Errorf("KeepHooks() over %q error = %v, and the file is %q; want %q and no change", content, err, contentOf(t, path), says)
		}
	}
}

func TestAFolderOfTheHooksIsReadBackAsTheKeyThatXPWroteAndAnswersAgainChangeThatKey(t *testing.T) {
	folders := []string{gittest.Whole("/records"), gittest.Whole("/it's records"), gittest.Whole("/caf\u00e9/records")}
	if runtime.GOOS != "windows" {
		folders = append(folders, `/a\b`, "/a \"b\"")
	}
	for _, folder := range folders {
		home := gittest.IsolateOnANewHost(t)
		for _, accepted := range []bool{true, true, false} {
			if err := config.KeepHooks(home, folder, accepted); err != nil {
				t.Fatalf("KeepHooks(%q, %t) error = %v", folder, accepted, err)
			}
		}
		content := contentOf(t, filepath.Join(home, ".config/xp/config.toml"))
		if found := read(t, home).Hooks; len(found) != 1 || found[folder] || strings.Count(content, " = ") != 1 {
			t.Errorf("after a yes, another and a no for %q the file is %q and is read as %v, want one key with the no", folder, content, found)
		}
	}
}

func TestOnWindowsTheAnswerAboutTheHooksIsOfTheFolderWhateverTheCaseOfItsLetters(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := writeConfig(t, filepath.Join(home, ".config"), "[hooks]\n'"+gittest.Whole("/records")+"' = false\n")
	upper := gittest.Whole("/RECORDS")

	err := config.KeepHooks(home, upper, true)

	accepted, answered := read(t, home).AnswerAbout(upper)
	if runtime.GOOS == "windows" {
		if want := "[hooks]\n'" + gittest.Whole("/records") + "' = true\n"; err != nil || contentOf(t, path) != want || !accepted || !answered {
			t.Errorf("KeepHooks() error = %v, the file is %q and the answer %t (%t); want %q, and the yes", err, contentOf(t, path), accepted, answered, want)
		}
		return
	}
	if err != nil || strings.Count(contentOf(t, path), " = ") != 2 || !accepted || !answered {
		t.Errorf("KeepHooks() error = %v, the file is %q and the answer %t (%t); want a key for each folder, and the yes", err, contentOf(t, path), accepted, answered)
	}
}
