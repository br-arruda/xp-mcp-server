package gitstore

import (
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

func TestOnWindowsTheSSHOfThePersonByAnyPathAndCaseAsksNothing(t *testing.T) {
	t.Cleanup(system.Pretend(true))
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
	for _, command := range []string{`"ssh -i key"`, `'/opt/ssh'x`, `/opt/ssh\ x`, `"unclosed/ssh`, `"" ssh`, `ssh 'unclosed`, `ssh -i "key`, `ssh -i key\`} {
		t.Setenv("GIT_SSH_COMMAND", command)

		if got := (Store{root: t.TempDir()}).sshWithoutQuestions(nil); got != command {
			t.Errorf("with %s ssh is started as %q, want it as it is", command, got)
		}
	}
}
