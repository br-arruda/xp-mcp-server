package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/standin"
)

const standsForXP = "XP_DEV_TEST_STANDS_FOR_XP"

var ofTheHome = []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "CODEX_HOME", "GIT_CONFIG_GLOBAL", "XP_PROJECT", "XP_ORGANIZATION"}

func TestMain(m *testing.M) {
	if os.Getenv(standsForXP) != "" {
		read, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%q %s\n", os.Args, read)
		for _, name := range ofTheHome {
			fmt.Println(os.Getenv(name))
		}
		os.Exit(7)
	}
	os.Exit(standin.Main(m))
}

func TestXPRunsInTheHomeOfTrialWhateverTheSessionHas(t *testing.T) {
	folder := t.TempDir()
	started := filepath.Join(folder, "xp-dev")
	putThisTestAt(t, programIn(filepath.Join(folder, "home")))
	for _, name := range ofTheHome {
		t.Setenv(name, filepath.Join(t.TempDir(), "of-the-person"))
	}
	t.Setenv(standsForXP, "1")
	var said strings.Builder

	status := run(started, []string{"create", "a title"}, strings.NewReader("what is sent"), &said, io.Discard)

	home := filepath.Join(folder, "home")
	want := fmt.Sprintf("%q what is sent\n", []string{started, "create", "a title"}) + strings.Join([]string{
		home, home, filepath.Join(home, ".config"), filepath.Join(home, ".local", "share"), filepath.Join(home, ".local", "state"),
		filepath.Join(home, ".cache"), filepath.Join(home, ".codex"), filepath.Join(home, ".gitconfig"),
		"", "",
	}, "\n") + "\n"
	if status != 7 || said.String() != want {
		t.Errorf("it ended with %d and said\n%s\nwant 7 and\n%s", status, said.String(), want)
	}
}

func TestWithNoPlaceOfTrialItSaysWhatMakesIt(t *testing.T) {
	var said strings.Builder

	status := run(filepath.Join(t.TempDir(), "xp-dev"), nil, strings.NewReader(""), io.Discard, &said)

	if status != 1 || !strings.Contains(said.String(), "mise run install-dev") {
		t.Errorf("it ended with %d and said %q, want 1 and the task that makes the place", status, said.String())
	}
}

func putThisTestAt(t *testing.T, place string) {
	t.Helper()
	this, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(this)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(place), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(place, content, 0o700); err != nil {
		t.Fatal(err)
	}
}
