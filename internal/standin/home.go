package standin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// MadeUp says to a process of tests that another gave it a home, which it neither changes nor takes away.
const MadeUp = "XP_TEST_HOME_MADE_UP"

// VariablesOfHome answers the names that the system and its programs ask the folder of the user by. On Windows there is
// no HOME among them, as in cmd and PowerShell.
func VariablesOfHome(home string) map[string]string {
	if runtime.GOOS != "windows" {
		return map[string]string{"HOME": home}
	}
	drive := filepath.VolumeName(home)
	// git looks for its home in the drive and the path before USERPROFILE.
	return map[string]string{"USERPROFILE": home, "HOMEDRIVE": drive, "HOMEPATH": strings.TrimPrefix(home, drive)}
}

// VariablesOfHost answers those of a host where nothing was configured, and writes in the folder aside what they need.
func VariablesOfHost(home, aside string) (map[string]string, error) {
	// Since 2.54 git cleans a small repository too, after a commit or a push, and goes on after its command ended: it
	// would still write in the folder of a test that is taken away. The configuration of the system is the one that no
	// test sets and that also the git of a remote reads, which before 2.47 obeys only receive.autogc after a push.
	withNoCleaning := filepath.Join(aside, "gitconfig")
	variables := VariablesOfHome(home)
	for name, value := range map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_DATA_HOME":   filepath.Join(aside, "xdg-data"),
		"XP_HOST":         "laptop",
		// The project and the organization of the person who runs the tests would come before the ones that they make.
		"XP_PROJECT":      "",
		"XP_ORGANIZATION": "",
		// Codex reads its agents under CODEX_HOME when it is set, which would leave the home of the test.
		"CODEX_HOME":          "",
		"GIT_CONFIG_SYSTEM":   withNoCleaning,
		"GIT_CONFIG_NOSYSTEM": "0",
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		// No test leaves this host: what is not a folder or a server of the test itself is refused by git.
		"GIT_ALLOW_PROTOCOL": "file:http",
	} {
		variables[name] = value
	}
	return variables, os.WriteFile(withNoCleaning, []byte("[maintenance]\n\tauto = false\n[receive]\n\tautogc = false\n"), 0o600)
}

// makeUpAHome gives the whole process one that is not of the person, for the test that forgets to ask for its own.
func makeUpAHome() (takeAway func(), err error) {
	if os.Getenv(MadeUp) != "" {
		return func() {}, nil
	}
	folder, err := os.MkdirTemp("", "xp-test-home")
	if err != nil {
		return nil, err
	}
	takeAway = func() { _ = os.RemoveAll(folder) }
	home := filepath.Join(folder, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return takeAway, err
	}
	variables, err := VariablesOfHost(home, folder)
	if err != nil {
		return takeAway, err
	}
	variables[MadeUp] = "1"
	if runtime.GOOS == "windows" {
		err = os.Unsetenv("HOME")
	}
	for name, value := range variables {
		if err == nil {
			err = os.Setenv(name, value)
		}
	}
	return takeAway, err
}
