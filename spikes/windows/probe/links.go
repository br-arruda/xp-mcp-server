//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	disableMaxPrivilege = 0x1
	luaToken            = 0x4
)

func restricted(flags uint32) (windows.Token, error) {
	var mine, made windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_QUERY, &mine); err != nil {
		return 0, err
	}
	defer func() { _ = mine.Close() }()
	create := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	done, _, err := create.Call(uintptr(mine), uintptr(flags), 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&made)))
	if done == 0 {
		return 0, err
	}
	return made, nil
}

func links() {
	developer, _ := exec.Command("reg", "query", `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`, "/v", "AllowDevelopmentWithoutDevLicense").CombinedOutput()
	say(10, "Developer Mode in the registry: %q", strings.Join(strings.Fields(string(developer)), " "))
	if len(os.Args) > 2 && os.Args[2] == "developer-mode-off" {
		developerModeOff()
		return
	}
	linksInner([]string{"as-the-runner"})
	for _, how := range []struct {
		name  string
		flags uint32
	}{{"without-privileges", disableMaxPrivilege}} {
		token, err := restricted(how.flags)
		if err != nil {
			say(10, "as=%s: no token: %s", how.name, errText(err))
			continue
		}
		cmd := exec.Command(self(), "links-inner", how.name)
		cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token)}
		output, err := cmd.CombinedOutput()
		fmt.Print(string(output))
		say(10, "as=%s: the probe ended: %s", how.name, errText(err))
	}
}

func describe(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return "lstat " + errText(err)
	}
	target, linkErr := os.Readlink(path)
	_, statErr := os.Stat(path)
	real, realErr := filepath.EvalSymlinks(path)
	return fmt.Sprintf("lstat-mode=%v size=%d readlink=%q (%s) stat=%s evalsymlinks=%q (%s)", info.Mode(), info.Size(), target, errText(linkErr), errText(statErr), real, errText(realErr))
}

func linksInner(args []string) {
	as := args[0]
	tell := func(format string, values ...any) { say(10, "as=%s "+format, append([]any{as}, values...)...) }
	for _, question := range [][]string{{"/priv"}, {"/groups"}} {
		output, _ := exec.Command("whoami", question...).CombinedOutput()
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, "SeCreateSymbolicLink") || strings.Contains(line, "Mandatory Label") || strings.Contains(line, "BUILTIN\\Administrators") {
				tell("whoami: %s", strings.Join(strings.Fields(line), " "))
			}
		}
	}
	base, err := os.MkdirTemp("", "links-"+as)
	if err != nil {
		tell("no folder to work in: %s", errText(err))
		return
	}
	file, folder := filepath.Join(base, "target.txt"), filepath.Join(base, "target-folder")
	_ = os.WriteFile(file, []byte("target\n"), 0o644)
	_ = os.MkdirAll(folder, 0o755)
	_ = os.WriteFile(filepath.Join(folder, "inside.txt"), []byte("inside\n"), 0o644)

	toFile, toFolder, relative := filepath.Join(base, "link-to-file"), filepath.Join(base, "link-to-folder"), filepath.Join(base, "link-relative")
	tell("os.Symlink to a file -> %s; %s", errText(os.Symlink(file, toFile)), describe(toFile))
	tell("os.Symlink to a folder -> %s; %s", errText(os.Symlink(folder, toFolder)), describe(toFolder))
	tell("os.Symlink with a relative target -> %s; %s", errText(os.Symlink("target-folder", relative)), describe(relative))
	tell("os.Link (hard link) -> %s", errText(os.Link(file, filepath.Join(base, "hard-link"))))

	junction := filepath.Join(base, "junction")
	output, err := exec.Command("cmd", "/c", "mklink", "/J", junction, folder).CombinedOutput()
	tell("mklink /J -> %s %q; %s", errText(err), strings.TrimSpace(string(output)), describe(junction))
	entries, err := os.ReadDir(junction)
	tell("os.ReadDir through the junction -> %s, %d entries", errText(err), len(entries))
	tell("os.Remove of the junction -> %s; the file inside the target: stat %s", errText(os.Remove(junction)), statText(filepath.Join(folder, "inside.txt")))
	_, _ = exec.Command("cmd", "/c", "mklink", "/J", junction, folder).CombinedOutput()
	tell("os.RemoveAll of the junction -> %s; the file inside the target: stat %s", errText(os.RemoveAll(junction)), statText(filepath.Join(folder, "inside.txt")))
	_, _ = exec.Command("cmd", "/c", "mklink", "/J", junction, folder).CombinedOutput()
	holding := filepath.Join(base, "holding")
	_ = os.MkdirAll(holding, 0o755)
	_ = os.Rename(junction, filepath.Join(holding, "junction"))
	tell("os.RemoveAll of a folder that holds the junction -> %s; the file inside the target: stat %s", errText(os.RemoveAll(holding)), statText(filepath.Join(folder, "inside.txt")))

	g := gitRun{base, base}
	origin := filepath.Join(base, "origin")
	if _, err := g.git(nil, "init", "--quiet", origin); err != nil {
		tell("git init -> %s", errText(err))
		return
	}
	g.dir = origin
	for _, key := range []string{"core.symlinks", "core.filemode"} {
		value, _ := g.git(nil, "config", "--get", key)
		tell("git init wrote %s=%q", key, value)
	}
	blob := func(content string) string {
		cmd := exec.Command("git", "hash-object", "-w", "--stdin")
		cmd.Dir, cmd.Stdin = origin, strings.NewReader(content)
		return strings.TrimSpace(string(must(cmd.Output())))
	}
	for _, entry := range []string{"100644," + blob("target\n") + ",target.txt", "120000," + blob("target.txt") + ",link", "100755," + blob("#!/bin/sh\necho ran\n") + ",run.sh"} {
		if output, err := g.git(nil, "update-index", "--add", "--cacheinfo", entry); err != nil {
			tell("update-index %s -> %s %s", entry, errText(err), output)
		}
	}
	if output, err := g.git(nil, "commit", "--quiet", "--message", "a link and a program"); err != nil {
		tell("commit -> %s %s", errText(err), output)
	}
	for _, symlinks := range []string{"", "true", "false"} {
		clone := filepath.Join(base, "clone-"+symlinks)
		args := []string{"clone", "--quiet"}
		if symlinks != "" {
			args = append(args, "-c", "core.symlinks="+symlinks)
		}
		g.dir = base
		output, err := g.git(nil, append(args, origin, clone)...)
		tell("clone with core.symlinks=%q -> %s %q", symlinks, errText(err), output)
		g.dir = clone
		for _, key := range []string{"core.symlinks", "core.filemode"} {
			value, _ := g.git(nil, "config", "--get", key)
			tell("clone with core.symlinks=%q has %s=%q", symlinks, key, value)
		}
		tell("clone with core.symlinks=%q: the record of mode 120000 is %s", symlinks, describe(filepath.Join(clone, "link")))
		content, _ := os.ReadFile(filepath.Join(clone, "link"))
		tell("clone with core.symlinks=%q: os.ReadFile of it gives %q", symlinks, content)
		tell("clone with core.symlinks=%q: the record of mode 100755 is %s", symlinks, describe(filepath.Join(clone, "run.sh")))
		status, _ := g.git(nil, "status", "--porcelain")
		index, _ := g.git(nil, "ls-files", "--stage")
		tell("clone with core.symlinks=%q: status=%q index=%q", symlinks, status, index)
		_ = os.Chmod(filepath.Join(clone, "run.sh"), 0o644)
		_ = os.WriteFile(filepath.Join(clone, "target.txt"), []byte("target\n"), 0o600)
		chmodErr := os.Chmod(filepath.Join(clone, "target.txt"), 0o755)
		status, _ = g.git(nil, "status", "--porcelain")
		tell("clone with core.symlinks=%q: after os.Chmod 0644 of the program and 0755 of the file (%s): status=%q; modes on disk %v and %v",
			symlinks, errText(chmodErr), status, modeOf(filepath.Join(clone, "run.sh")), modeOf(filepath.Join(clone, "target.txt")))
		_ = os.WriteFile(filepath.Join(clone, "new.sh"), []byte("#!/bin/sh\n"), 0o755)
		_, _ = g.git(nil, "add", "new.sh")
		index, _ = g.git(nil, "ls-files", "--stage", "new.sh")
		tell("clone with core.symlinks=%q: a file written with 0755 and added is in the index as %q", symlinks, index)
		output, err = g.git(nil, "update-index", "--chmod=+x", "new.sh")
		index, _ = g.git(nil, "ls-files", "--stage", "new.sh")
		tell("clone with core.symlinks=%q: update-index --chmod=+x -> %s %q; index %q", symlinks, errText(err), output, index)
	}
}

func statText(path string) string {
	_, err := os.Stat(path)
	return errText(err)
}

func modeOf(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return errText(err)
	}
	return info.Mode().String()
}

const developerKey = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`

// developerModeOff is the machine of a person who turned nothing on: only links are tried, the rest was seen.
func developerModeOff() {
	set := func(value string) {
		output, err := exec.Command("reg", "add", developerKey, "/v", "AllowDevelopmentWithoutDevLicense", "/t", "REG_DWORD", "/d", value, "/f").CombinedOutput()
		say(10, "Developer Mode set to %s in the registry: %s %q", value, errText(err), strings.TrimSpace(string(output)))
	}
	set("0")
	defer set("1")
	linksOnly([]string{"developer-mode-off-as-the-runner"})
	token, err := restricted(disableMaxPrivilege)
	if err != nil {
		say(10, "no token: %s", errText(err))
		return
	}
	cmd := exec.Command(self(), "links-only", "developer-mode-off-without-privileges")
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(token)}
	output, err := cmd.CombinedOutput()
	fmt.Print(string(output))
	say(10, "developer-mode-off-without-privileges: the probe ended: %s", errText(err))
}

func linksOnly(args []string) {
	as := args[0]
	tell := func(format string, values ...any) { say(10, "as=%s "+format, append([]any{as}, values...)...) }
	output, _ := exec.Command("whoami", "/priv").CombinedOutput()
	tell("whoami /priv names SeCreateSymbolicLinkPrivilege: %v", strings.Contains(string(output), "SeCreateSymbolicLinkPrivilege"))
	base, err := os.MkdirTemp("", "links-"+as)
	if err != nil {
		tell("no folder to work in: %s", errText(err))
		return
	}
	file, folder := filepath.Join(base, "target.txt"), filepath.Join(base, "target-folder")
	_ = os.WriteFile(file, []byte("target\n"), 0o644)
	_ = os.MkdirAll(folder, 0o755)
	tell("os.Symlink to a file -> %s", errText(os.Symlink(file, filepath.Join(base, "link-to-file"))))
	tell("os.Symlink to a folder -> %s", errText(os.Symlink(folder, filepath.Join(base, "link-to-folder"))))
	tell("os.Link (hard link) -> %s", errText(os.Link(file, filepath.Join(base, "hard-link"))))
	made, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(base, "junction"), folder).CombinedOutput()
	tell("mklink /J -> %s %q", errText(err), firstLine(string(made)))
	g := gitRun{base, base}
	origin := filepath.Join(base, "origin")
	_, _ = g.git(nil, "init", "--quiet", origin)
	g.dir = origin
	blob := func(content string) string {
		cmd := exec.Command("git", "hash-object", "-w", "--stdin")
		cmd.Dir, cmd.Stdin = origin, strings.NewReader(content)
		hash, _ := cmd.Output()
		return strings.TrimSpace(string(hash))
	}
	_, _ = g.git(nil, "update-index", "--add", "--cacheinfo", "100644,"+blob("target\n")+",target.txt")
	_, _ = g.git(nil, "update-index", "--add", "--cacheinfo", "120000,"+blob("target.txt")+",link")
	_, _ = g.git(nil, "commit", "--quiet", "--message", "a link")
	g.dir = base
	said, err := g.git(nil, "clone", "--quiet", "-c", "core.symlinks=true", origin, filepath.Join(base, "clone"))
	tell("clone with core.symlinks=true -> %s %q; the record of mode 120000 is %s", errText(err), said, describe(filepath.Join(base, "clone", "link")))
}
