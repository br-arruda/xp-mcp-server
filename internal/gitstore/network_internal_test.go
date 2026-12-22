package gitstore

import (
	"os"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestOnWindowsTheSSHOfThePersonByAnyPathAndCaseAsksNothing(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	withNoConfigurationOfThePerson(t)
	for _, command := range []string{"ssh.exe", "C:/Windows/System32/OpenSSH/ssh.exe -i key", "C:/tools/SSH.EXE"} {
		t.Setenv("GIT_SSH_COMMAND", command)

		if got, want := (Store{root: t.TempDir()}).sshWithoutQuestions(nil), command+" -o BatchMode=yes"; got != want {
			t.Errorf("with %s ssh is started as %q, want %q", command, got, want)
		}
	}
}

func TestTheSSHOfThePersonInQuotesOrWithEscapesAsShWouldReadItAsksNothing(t *testing.T) {
	for onWindows, commands := range map[bool][]string{
		true:  {`"C:\Program Files\OpenSSH\ssh.exe" -i key`, `'C:\Program Files\OpenSSH\ssh.exe' -i key`, `C:/Program\ Files/OpenSSH/ssh.exe`},
		false: {`"/opt/open ssh/bin/ssh" -i key`, `'/opt/open ssh/bin/ssh'`, `/opt/open\ ssh/bin/ss"h"`, `"/opt/a \"b\"/ssh" -v`, `s\sh`},
	} {
		t.Run(map[bool]string{true: "windows", false: "unix"}[onWindows], func(t *testing.T) {
			t.Cleanup(system.Pretend(onWindows))
			withNoConfigurationOfThePerson(t)
			for _, command := range commands {
				t.Setenv("GIT_SSH_COMMAND", command)

				if got, want := (Store{root: t.TempDir()}).sshWithoutQuestions(nil), command+" -o BatchMode=yes"; got != want {
					t.Errorf("with %s ssh is started as %q, want %q", command, got, want)
				}
			}
		})
	}
}

func TestAProgramThatShWouldNotReadAsSSHIsLeftAsThePersonWroteIt(t *testing.T) {
	withNoConfigurationOfThePerson(t)
	for _, command := range []string{`"ssh -i key"`, `'/opt/ssh'x`, `/opt/ssh\ x`, `"unclosed/ssh`, `"" ssh`, `ssh 'unclosed`, `ssh -i "key`, `ssh -i key\`} {
		t.Setenv("GIT_SSH_COMMAND", command)

		if got := (Store{root: t.TempDir()}).sshWithoutQuestions(nil); got != command {
			t.Errorf("with %s ssh is started as %q, want it as it is", command, got)
		}
	}
}

func TestOnWindowsAnSSHThatGitSSHNamesByAnyPathAndCaseAsksNothing(t *testing.T) {
	t.Cleanup(system.Pretend(true))
	withNoConfigurationOfThePerson(t)
	t.Setenv("GIT_SSH_COMMAND", "")
	for program, want := range map[string]string{
		`C:\Windows\System32\OpenSSH\ssh.exe`: `'C:/Windows/System32/OpenSSH/ssh.exe' -o BatchMode=yes`,
		`C:\Program Files\it's\SSH.EXE`:       `'C:/Program Files/it'\''s/SSH.EXE' -o BatchMode=yes`,
		"ssh":                                 `'ssh' -o BatchMode=yes`,
		`C:\Program Files\PuTTY\plink.exe`:    `'C:/Program Files/PuTTY/plink.exe' -batch`,
		`C:\tools\tunnel.exe`:                 "",
	} {
		t.Setenv("GIT_SSH", program)

		if got := (Store{root: t.TempDir()}).sshWithoutQuestions(nil); got != want {
			t.Errorf("with GIT_SSH=%s ssh is started as %q, want %q", program, got, want)
		}
	}
}

func TestElsewhereTheProgramThatGitSSHNamesIsLeftToGit(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	withNoConfigurationOfThePerson(t)
	t.Setenv("GIT_SSH_COMMAND", "")
	t.Setenv("GIT_SSH", "/usr/bin/ssh")

	if got := (Store{root: t.TempDir()}).sshWithoutQuestions(nil); got != "" {
		t.Errorf("with GIT_SSH=/usr/bin/ssh ssh is started as %q, want what git does with the variable", got)
	}
}

func TestElsewhereAPlinkIsLeftAsThePersonWroteIt(t *testing.T) {
	t.Cleanup(system.Pretend(false))
	withNoConfigurationOfThePerson(t)
	t.Setenv("GIT_SSH_VARIANT", "plink")
	t.Setenv("GIT_SSH_COMMAND", "plink -v")

	if got := (Store{root: t.TempDir()}).sshWithoutQuestions(nil); got != "plink -v" {
		t.Errorf("with plink -v ssh is started as %q, want it as it is", got)
	}
}

func withNoConfigurationOfThePerson(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_SSH_VARIANT", "auto")
}
