//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// whoAmI is the probe when it is named xp: it says how it sees its own path.
func whoAmI() {
	executable, err := os.Executable()
	found, lookErr := exec.LookPath(os.Args[0])
	_, statErr := os.Stat(os.Args[0])
	absolute, _ := filepath.Abs(os.Args[0])
	real, _ := filepath.EvalSymlinks(executable)
	say(6, "  args0=%q executable=%q (%s) evalsymlinks=%q lookpath(args0)=%q (%s) stat(args0)=%s abs(args0)=%q",
		os.Args[0], executable, errText(err), real, found, errText(lookErr), errText(statErr), absolute)
}

func argsProbe() {
	base := must(os.MkdirTemp("", "args"))
	bin, other, linked := filepath.Join(base, "bin"), filepath.Join(base, "elsewhere"), filepath.Join(base, "linked")
	full := filepath.Join(bin, "xp.exe")
	copyFile(self(), full)
	must(0, os.MkdirAll(other, 0o755))
	must(0, os.MkdirAll(linked, 0o755))
	link := filepath.Join(linked, "xp.exe")
	say(6, "symbolic link %s", errText(os.Symlink(full, link)))
	must(0, os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")))
	noSuffix := strings.TrimSuffix(full, ".exe")

	run := func(label, dir string, cmd *exec.Cmd) {
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		say(6, "started-by=%s -> %s", label, errText(err))
		fmt.Print(string(output))
	}
	shell := func(name string, before []string, lines ...string) {
		if _, err := exec.LookPath(name); err != nil {
			say(6, "started-by=%s: not on this machine", name)
			return
		}
		for _, line := range lines {
			run(fmt.Sprintf("%s %q in another folder", name, line), other, exec.Command(name, append(copied(before), line)...))
		}
	}
	shell("cmd", []string{"/c"}, "xp", "xp.exe", "XP", full, noSuffix)
	run(`cmd ".\xp" in its folder`, bin, exec.Command("cmd", "/c", `.\xp`))
	shell("powershell", []string{"-NoProfile", "-Command"}, "xp", "xp.exe", "& '"+full+"'", "& '"+noSuffix+"'", "& '"+link+"'")
	run(`powershell ".\xp" in its folder`, bin, exec.Command("powershell", "-NoProfile", "-Command", `.\xp`))
	shell("pwsh", []string{"-NoProfile", "-Command"}, "xp", "xp.exe", "& '"+full+"'")
	shell("bash", []string{"-c"}, "xp", "xp.exe")
	shell("node", []string{"-e"},
		"require('child_process').spawnSync('xp',['serve'],{stdio:'inherit'})",
		"require('child_process').spawnSync('xp.exe',['serve'],{stdio:'inherit'})",
		"require('child_process').spawnSync('xp',['serve'],{stdio:'inherit',shell:true})",
		"require('child_process').spawnSync("+fmt.Sprintf("%q", noSuffix)+",['serve'],{stdio:'inherit'})")

	run(`Go exec.Command("xp")`, other, exec.Command("xp"))
	run(`Go exec.Command("xp.exe")`, other, exec.Command("xp.exe"))
	run(`Go exec.Command(full path without .exe)`, other, exec.Command(noSuffix))
	run(`Go exec.Cmd{Path: full, Args: ["xp"]}`, other, &exec.Cmd{Path: full, Args: []string{"xp"}})
	run(`Go exec.Cmd{Path: full, Args: ["anything at all"]}`, other, &exec.Cmd{Path: full, Args: []string{"anything at all"}})
	run(`Go exec.Command(symbolic link)`, other, exec.Command(link))
	lower := strings.ToLower(full)
	run(`Go exec.Command(full path in lower case)`, other, exec.Command(lower))
}

func copied(values []string) []string { return append([]string{}, values...) }
