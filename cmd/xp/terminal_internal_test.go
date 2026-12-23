package main

import (
	"errors"
	"image/color"
	"testing"
)

func TestAConsoleOfWindowsIsATerminalOnlyWhenItObeysTheSequencesWhateverTERMSays(t *testing.T) {
	for _, one := range []struct {
		kind      string
		isConsole bool
		want      bool
		wantAsked bool
	}{
		{"xterm-256color", false, false, true},
		{"xterm-256color", true, true, true},
		{"", true, true, true},
		{"", false, false, true},
		{"dumb", true, false, false},
		{"dumb", false, false, false},
	} {
		asked := false
		got := showsStyle("windows", one.kind, func() bool {
			asked = true
			return one.isConsole
		})
		if got != one.want || asked != one.wantAsked {
			t.Errorf("on Windows with TERM=%q and a console that obeys the sequences %v: a terminal %v, the console asked %v; want %v and %v",
				one.kind, one.isConsole, got, asked, one.want, one.wantAsked)
		}
	}
}

func TestOnAnotherSystemTERMSaysWhatIsATerminalAndTheConsoleIsAskedOnlyWithNone(t *testing.T) {
	for _, system := range []string{"linux", "darwin"} {
		for _, one := range []struct {
			kind      string
			isConsole bool
			want      bool
		}{
			{"xterm-256color", false, true},
			{"xterm-256color", true, true},
			{"", true, true},
			{"", false, false},
			{"dumb", true, false},
			{"dumb", false, false},
		} {
			asked := false
			got := showsStyle(system, one.kind, func() bool {
				asked = true
				return one.isConsole
			})
			if got != one.want || asked != (one.kind == "") {
				t.Errorf("on %s with TERM=%q and a console that obeys the sequences %v: a terminal %v, the console asked %v; want %v, and the console asked only with no TERM",
					system, one.kind, one.isConsole, got, asked, one.want)
			}
		}
	}
}

func TestAConsoleOfWindowsIsNotAskedForItsBackgroundAndHasTheDarkOne(t *testing.T) {
	environment := map[string]string{}
	inEnvironment := func(name string) string { return environment[name] }
	unanswered := func() (color.Color, error) {
		t.Error("the console was asked for its background, and one that does not answer is waited for")
		return nil, errors.New("no answer")
	}

	if got, err := backgroundOf(inEnvironment, askedOn("windows", unanswered)); got != "dark" || err != nil {
		t.Errorf("on Windows the background is %q, error %v; want dark", got, err)
	}
	environment["XP_STYLE"] = "light"
	if got, _ := backgroundOf(inEnvironment, askedOn("windows", unanswered)); got != "light" {
		t.Errorf("on Windows with XP_STYLE=light the background is %q, want light", got)
	}
	environment["XP_STYLE"] = "none"
	if got, _ := backgroundOf(inEnvironment, askedOn("windows", unanswered)); got != "" {
		t.Errorf("on Windows with XP_STYLE=none the background is %q, want none", got)
	}
}

func TestATerminalOfAnotherSystemIsAskedForItsBackgroundAndHasNoneWithNoAnswer(t *testing.T) {
	for _, system := range []string{"linux", "darwin"} {
		asked := false
		got, err := backgroundOf(func(string) string { return "" }, askedOn(system, func() (color.Color, error) {
			asked = true
			return nil, errors.New("no answer")
		}))
		if got != "" || err != nil || !asked {
			t.Errorf("on %s the background is %q, error %v, asked %v; want none, and the terminal asked", system, got, err, asked)
		}
	}
}
