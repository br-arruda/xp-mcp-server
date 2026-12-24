package config_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/config"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/inuse"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// The file is replaced by its real path, which on Windows may name the folders otherwise.
func configurationOf(t *testing.T, home string) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(writeConfig(t, filepath.Join(home, ".config"), "# mine\n"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOnWindowsAConfigurationThatAnotherProgramKeepsOpenIsLeftWholeUntilItIsClosed(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := configurationOf(t, home)
	t.Cleanup(system.Pretend(true))
	release := inuse.Hold(path, math.MaxInt)
	chosen := map[string]string{"git": gittest.Whole("/new/git")}

	err := config.KeepPrograms(home, chosen, nil)

	if err == nil || !strings.Contains(err.Error(), path+" is in use by another program, so nothing was written; try again") {
		t.Errorf("KeepPrograms() error = %v, want one that names the configuration that is in use", err)
	}
	if got := contentOf(t, path); got != "# mine\n" {
		t.Errorf("the configuration is %q, want it as it was", got)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".config.toml-*")); len(left) > 0 {
		t.Errorf("left beside the configuration: %v", left)
	}

	release()
	keep(t, home, chosen)
	if got := contentOf(t, path); !strings.HasPrefix(got, "# mine\n") || !strings.Contains(got, "[programs]") {
		t.Errorf("the configuration is %q, want the programs kept in it", got)
	}
}

func TestOnWindowsAConfigurationThatAnotherProgramOpensForAMomentIsWritten(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := configurationOf(t, home)
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.Hold(path, 3))

	if err := config.KeepHooks(home, filepath.Join(home, "records"), true); err != nil {
		t.Fatalf("KeepHooks() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil || !strings.Contains(contentOf(t, path), "[hooks]") {
		t.Errorf("the configuration is %q (%v), want the answer kept in it", contentOf(t, path), err)
	}
}

func TestOnWindowsWhatAPersonSavesInTheConfigurationWhileItIsWaitedForIsLeftAsTheySavedIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := configurationOf(t, home)
	const saved = "# mine\n# by hand\n"
	t.Cleanup(system.Pretend(true))
	t.Cleanup(inuse.HoldWhile(path, 1, func() { writeConfig(t, filepath.Join(home, ".config"), saved) }))
	chosen := map[string]string{"git": gittest.Whole("/new/git")}

	err := config.KeepPrograms(home, chosen, nil)

	if err == nil || !strings.Contains(err.Error(), "was changed while xp was writing it") || !strings.Contains(err.Error(), "[programs]\ngit = ") {
		t.Errorf("KeepPrograms() error = %v, want one that says the configuration was changed, and what to write in it", err)
	}
	if got := contentOf(t, path); got != saved {
		t.Errorf("the configuration is %q, want what the person saved, %q", got, saved)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".config.toml-*")); len(left) > 0 {
		t.Errorf("left beside the configuration: %v", left)
	}

	keep(t, home, chosen)
	if got := contentOf(t, path); !strings.HasPrefix(got, saved) || !strings.Contains(got, "[programs]") {
		t.Errorf("the configuration is %q, want the programs kept after what the person saved", got)
	}
}
