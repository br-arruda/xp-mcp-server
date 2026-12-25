package config_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

// A table made from what was there before the save would bring back what the person corrected.
func checkSavedMeanwhile(t *testing.T, err error) {
	t.Helper()
	const want = "was changed while xp was writing it, so nothing was written; the same command, run again, writes in what is there now"
	if err == nil || !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "[programs]") {
		t.Errorf("KeepPrograms() error = %v, want one that ends with %q, and no table", err, want)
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

	checkSavedMeanwhile(t, err)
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

func TestWhatAPersonSavesInTheConfigurationRightBeforeItIsReplacedIsLeftAsTheySavedIt(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := configurationOf(t, home)
	const saved = "# mine\n# by hand\n"
	config.BeforeEachLook(t, func(int) error {
		writeConfig(t, filepath.Join(home, ".config"), saved)
		return nil
	})

	checkSavedMeanwhile(t, config.KeepPrograms(home, map[string]string{"git": gittest.Whole("/new/git")}, nil))

	if got := contentOf(t, path); got != saved {
		t.Errorf("the configuration is %q, want what the person saved, %q", got, saved)
	}
}

func TestOnWindowsAConfigurationThatCannotBeReadForAMomentBeforeTheFirstTryIsWaitedFor(t *testing.T) {
	home := gittest.IsolateOnANewHost(t)
	path := configurationOf(t, home)
	t.Cleanup(system.Pretend(true))
	config.BeforeEachLook(t, func(look int) error {
		if look == 1 {
			return &os.PathError{Op: "open", Path: path, Err: syscall.Errno(32)}
		}
		return nil
	})

	keep(t, home, map[string]string{"git": gittest.Whole("/new/git")})

	if got := contentOf(t, path); !strings.HasPrefix(got, "# mine\n") || !strings.Contains(got, "[programs]") {
		t.Errorf("the configuration is %q, want the programs kept in it", got)
	}
}
