//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// called is what reached the stand-in editor.
type called struct {
	Args        []string
	CommandLine string
	Parent      string
	Stdin       string
}

// fakeEditor writes what it was called with, so that the probe sees what reached the editor.
func fakeEditor() {
	said := called{Args: os.Args[1:], CommandLine: windows.UTF16PtrToString(windows.GetCommandLine())}
	all := processes()
	said.Parent = all[all[uint32(os.Getpid())].parent].name
	if os.Getenv("SPIKE_ECHO") != "" {
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		said.Stdin = line
		fmt.Print("editor read: " + line)
	}
	if out := os.Getenv("SPIKE_ARGS_OUT"); out != "" {
		_ = os.WriteFile(out, must(json.Marshal(said)), 0o600)
	}
	code := 0
	_, _ = fmt.Sscan(os.Getenv("SPIKE_EXIT"), &code)
	os.Exit(code)
}

func encoded(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, 0, 2*len(units))
	for _, unit := range units {
		raw = append(raw, byte(unit), byte(unit>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

type invocation struct {
	name string
	args func(editor, file string) []string
}

var invocations = []invocation{
	{"call-operator, file in $env, exit $LASTEXITCODE", func(editor, _ string) []string {
		return []string{"-NoProfile", "-Command", "& " + editor + " $env:XP_SPIKE_FILE; exit $LASTEXITCODE"}
	}},
	{"call-operator, file in $env, -EncodedCommand", func(editor, _ string) []string {
		return []string{"-NoProfile", "-EncodedCommand", encoded("& " + editor + " $env:XP_SPIKE_FILE; exit $LASTEXITCODE")}
	}},
	{"call-operator, file in single quotes in the text", func(editor, file string) []string {
		return []string{"-NoProfile", "-Command", "& " + editor + " '" + strings.ReplaceAll(file, "'", "''") + "'; exit $LASTEXITCODE"}
	}},
}

type editorRun struct {
	exit           int
	argv           []string
	called         bool
	stderr, stdout string
	took           time.Duration
}

func runEditor(shell string, args []string, file string, exit int) editorRun {
	out := filepath.Join(os.TempDir(), fmt.Sprintf("editor-args-%d.json", time.Now().UnixNano()))
	ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Env = append(os.Environ(), "XP_SPIKE_FILE="+file, "SPIKE_ARGS_OUT="+out, fmt.Sprint("SPIKE_EXIT=", exit))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	started := time.Now()
	err := cmd.Run()
	run := editorRun{took: time.Since(started), stdout: firstLine(stdout.String()), stderr: firstLine(stderr.String())}
	if err != nil {
		run.exit = -1
		if cmd.ProcessState != nil {
			run.exit = cmd.ProcessState.ExitCode()
		}
	}
	if written, err := os.ReadFile(out); err == nil {
		run.called = true
		var said called
		_ = json.Unmarshal(written, &said)
		run.argv = said.Args
		_ = os.Remove(out)
	}
	return run
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(line) > 160 {
		line = line[:160]
	}
	return strings.TrimSpace(line)
}

func editor() {
	base := must(os.MkdirTemp("", "editor"))
	plain, spaced := filepath.Join(base, "plain"), filepath.Join(base, "with space")
	copyFile(self(), filepath.Join(plain, "fake-editor.exe"))
	copyFile(self(), filepath.Join(spaced, "fake-editor.exe"))
	must(0, os.WriteFile(filepath.Join(plain, "fakecode.cmd"), []byte("@echo off\r\nsetlocal\r\n\"%~dp0fake-editor.exe\" --from-cmd %*\r\nendlocal\r\n"), 0o755))
	must(0, os.Setenv("PATH", plain+string(os.PathListSeparator)+os.Getenv("PATH")))

	withoutShell(base, plain, spaced)
	throughCmd(base, plain, spaced)

	shells := []string{}
	for _, shell := range []string{"powershell", "pwsh"} {
		path, err := exec.LookPath(shell)
		say(5, "shell=%s found=%q %s", shell, path, errText(err))
		if err == nil {
			shells = append(shells, shell)
			version, _ := exec.Command(shell, "-NoProfile", "-Command", "$PSVersionTable.PSVersion.ToString()").CombinedOutput()
			say(5, "shell=%s version=%s", shell, strings.TrimSpace(string(version)))
		}
	}
	for _, shell := range shells {
		for _, args := range [][]string{{"-NoProfile", "-Command", "exit"}, {"-Command", "exit"}, {"-NoProfile", "-NonInteractive", "-NoLogo", "-Command", "exit"}} {
			times := []time.Duration{}
			for range 8 {
				started := time.Now()
				_ = exec.Command(shell, args...).Run()
				times = append(times, time.Since(started).Round(time.Millisecond))
			}
			slices.Sort(times)
			say(5, "start-time shell=%s args=%v min=%v median=%v max=%v", shell, args, times[0], times[len(times)/2], times[len(times)-1])
		}
	}
	times := []time.Duration{}
	for range 8 {
		started := time.Now()
		_ = exec.Command("cmd", "/c", "exit").Run()
		times = append(times, time.Since(started).Round(time.Millisecond))
	}
	slices.Sort(times)
	say(5, "start-time shell=cmd args=[/c exit] min=%v median=%v max=%v", times[0], times[len(times)/2], times[len(times)-1])

	type value struct {
		name, text string
		before     []string
	}
	inSpaced := filepath.Join(spaced, "fake-editor.exe")
	editors := []value{
		{"program-of-the-PATH", "fake-editor", nil},
		{"program-with-an-argument", "fake-editor --wait", []string{"--wait"}},
		{"double-quoted-path-with-space-and-argument", `"` + inSpaced + `" --wait`, []string{"--wait"}},
		{"single-quoted-path-with-space-and-argument", `'` + inSpaced + `' --wait`, []string{"--wait"}},
		{"bare-path-with-space", inSpaced, nil},
		{"cmd-shim-with-an-argument", "fakecode --wait", []string{"--from-cmd", "--wait"}},
		{"argument-with-double-quotes", `fake-editor -n "two words"`, []string{"-n", "two words"}},
		{"full-path-no-space", filepath.Join(plain, "fake-editor.exe") + " --wait", []string{"--wait"}},
	}
	files := []string{"plain.md", "two words.md", "it's.md", "a&whoami.md", "x;y.md", "$(1+1).md", "`tick.md", "%OS%.md", "[b].md",
		"caret^.md", "(paren).md", "comma,name.md", "@{x}.md", "#hash.md", "-dash.md", "two  spaces'and quote.md"}
	inAll := []string{"program-with-an-argument", "double-quoted-path-with-space-and-argument", "cmd-shim-with-an-argument"}
	folder := filepath.Join(base, "files of the person")
	must(0, os.MkdirAll(folder, 0o755))
	for _, shell := range shells {
		for _, how := range invocations {
			passed, failed := 0, 0
			for _, edit := range editors {
				for _, name := range files {
					if !slices.Contains(inAll, edit.name) && name != "two words.md" {
						continue
					}
					file := filepath.Join(folder, name)
					run := runEditor(shell, how.args(edit.text, file), file, 0)
					good := run.called && run.exit == 0 && slices.Equal(run.argv, append(slices.Clone(edit.before), file))
					if good {
						passed++
						continue
					}
					failed++
					say(5, "WRONG shell=%s invocation=%q editor=%s file=%q exit=%d called=%v argv=%q stderr=%q stdout=%q",
						shell, how.name, edit.name, name, run.exit, run.called, run.argv, run.stderr, run.stdout)
				}
			}
			say(5, "SUMMARY shell=%s invocation=%q right=%d wrong=%d", shell, how.name, passed, failed)
		}
		file := filepath.Join(folder, "plain.md")
		for _, script := range []string{"& fake-editor $env:XP_SPIKE_FILE; exit $LASTEXITCODE", "& fake-editor $env:XP_SPIKE_FILE", "fake-editor $env:XP_SPIKE_FILE",
			"& fakecode $env:XP_SPIKE_FILE; exit $LASTEXITCODE", "& no-such-editor $env:XP_SPIKE_FILE; exit $LASTEXITCODE", "& fake-editor 'unclosed $env:XP_SPIKE_FILE; exit $LASTEXITCODE"} {
			run := runEditor(shell, []string{"-NoProfile", "-Command", script}, file, 3)
			say(5, "exit-status shell=%s script=%q editor-exits=3 -> exit=%d called=%v stderr=%q took=%v", shell, script, run.exit, run.called, run.stderr, run.took.Round(time.Millisecond))
		}
	}
}

// withoutShell is the editor as a program and a list of arguments, started by Go with no shell between them.
func withoutShell(base, plain, spaced string) {
	shim := "@echo off\r\nsetlocal\r\n\"%~dp0fake-editor.exe\" --from-cmd %*\r\nendlocal\r\n"
	must(0, os.WriteFile(filepath.Join(spaced, "fakecode.cmd"), []byte(shim), 0o755))
	must(0, os.WriteFile(filepath.Join(plain, "fakebat.bat"), []byte(shim), 0o755))
	say(5, "no-shell: PATHEXT=%q", os.Getenv("PATHEXT"))
	type program struct {
		name, path string
		before     []string
	}
	programs := []program{
		{"bare name of an .exe", "fake-editor", nil},
		{"bare name of a .cmd", "fakecode", []string{"--from-cmd"}},
		{"bare name of a .bat", "fakebat", []string{"--from-cmd"}},
		{"name with .cmd", "fakecode.cmd", []string{"--from-cmd"}},
		{"full path of an .exe in a folder with a space", filepath.Join(spaced, "fake-editor.exe"), nil},
		{"full path of an .exe in a folder with a space, without .exe", filepath.Join(spaced, "fake-editor"), nil},
		{"full path of a .cmd in a folder with a space", filepath.Join(spaced, "fakecode.cmd"), []string{"--from-cmd"}},
		{"full path of a .cmd in a folder with a space, without .cmd", filepath.Join(spaced, "fakecode"), []string{"--from-cmd"}},
	}
	for _, one := range programs {
		found, err := exec.LookPath(one.path)
		say(5, "no-shell: exec.LookPath(%s) -> %q %s", one.name, found, errText(err))
	}
	names := []string{"plain.md", "two words.md", "it's.md", "a&whoami.md", "x;y.md", "$(1+1).md", "`tick.md", "%OS%.md", "%PATH%.md", "100%.md", "[b].md",
		"caret^.md", "(paren).md", "comma,name.md", "@{x}.md", "#hash.md", "-dash.md", "two  spaces'and quote.md", "bang!.md", "equals=.md", "a&b c%d^e.md", "é ünï.md"}
	folders := []string{filepath.Join(base, "plain-files"), filepath.Join(base, "files of the person"), filepath.Join(base, "R&D 100% (x)")}
	extra := [][]string{{"--wait"}, {"-c", "set x=1", "--wait"}}
	for _, one := range programs {
		right, wrong := 0, 0
		for _, folder := range folders {
			must(0, os.MkdirAll(folder, 0o755))
			for _, name := range names {
				for _, given := range extra {
					file := filepath.Join(folder, name)
					out := filepath.Join(os.TempDir(), fmt.Sprintf("direct-args-%d.json", time.Now().UnixNano()))
					cmd := exec.Command(one.path, append(slices.Clone(given), file)...)
					cmd.Env = append(os.Environ(), "SPIKE_ARGS_OUT="+out)
					var stderr strings.Builder
					cmd.Stderr = &stderr
					err := cmd.Run()
					var said called
					written, readErr := os.ReadFile(out)
					_ = json.Unmarshal(written, &said)
					_ = os.Remove(out)
					wanted := append(append(slices.Clone(one.before), given...), file)
					if err == nil && readErr == nil && slices.Equal(said.Args, wanted) {
						right++
						if right == 1 {
							say(5, "no-shell: FIRST-RIGHT program=%q parent-of-the-editor=%q command-line-of-the-editor=%q", one.name, said.Parent, said.CommandLine)
						}
						continue
					}
					wrong++
					say(5, "no-shell: WRONG program=%q folder=%q file=%q extra=%q -> run=%s called=%v args=%q command-line=%q stderr=%q",
						one.name, filepath.Base(folder), name, given, errText(err), readErr == nil, said.Args, said.CommandLine, firstLine(stderr.String()))
				}
			}
		}
		say(5, "no-shell: SUMMARY program=%q right=%d wrong=%d", one.name, right, wrong)
	}
	file := filepath.Join(folders[1], "plain.md")
	for _, one := range programs[:4] {
		out := filepath.Join(os.TempDir(), fmt.Sprintf("direct-args-%d.json", time.Now().UnixNano()))
		cmd := exec.Command(one.path, "--wait", file)
		cmd.Env = append(os.Environ(), "SPIKE_ARGS_OUT="+out, "SPIKE_EXIT=3", "SPIKE_ECHO=1")
		cmd.Stdin = strings.NewReader("typed by the person\n")
		var stdout strings.Builder
		cmd.Stdout = &stdout
		started := time.Now()
		err := cmd.Run()
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		var said called
		written, _ := os.ReadFile(out)
		_ = json.Unmarshal(written, &said)
		say(5, "no-shell: program=%q editor-exits=3 -> %s exit=%d; stdin reached the editor as %q; stdout of the editor came as %q; took=%v",
			one.name, errText(err), code, said.Stdin, strings.TrimSpace(stdout.String()), time.Since(started).Round(time.Millisecond))
	}
	for _, missing := range []string{"no-such-editor", filepath.Join(spaced, "no-such.exe"), "fakecode.cmd --wait"} {
		err := exec.Command(missing, file).Run()
		say(5, "no-shell: a program that is not there, %q -> %s", missing, errText(err))
	}
	// What the person may have today in EDITOR: one text, which with no shell has to be split by xp itself.
	say(5, "no-shell: exec.Command(%q) as one name -> %s", "fake-editor --wait", errText(exec.Command("fake-editor --wait", file).Run()))
}

// throughCmd is what xp itself would have to do for an editor that is a batch file: write the line of cmd.exe, since
// the one that Go writes for a program is read in another way by cmd.
func throughCmd(base, plain, spaced string) {
	shims := map[string]string{
		"with-setlocal": "@echo off\r\nsetlocal\r\n\"%~dp0fake-editor.exe\" --from-cmd %*\r\nendlocal\r\n",
		"bare":          "@echo off\r\n\"%~dp0fake-editor.exe\" --from-cmd %*\r\n",
		"exit-b":        "@echo off\r\nsetlocal\r\n\"%~dp0fake-editor.exe\" --from-cmd %*\r\nexit /b %ERRORLEVEL%\r\n",
		"as-code.cmd":   "@echo off\r\nsetlocal\r\nset VSCODE_DEV=\r\nset ELECTRON_RUN_AS_NODE=1\r\n\"%~dp0fake-editor.exe\" \"%~dp0cli.js\" %*\r\nIF %ERRORLEVEL% NEQ 0 EXIT /b %ERRORLEVEL%\r\nendlocal\r\n",
	}
	for name, text := range shims {
		must(0, os.WriteFile(filepath.Join(spaced, "shim-"+name+".cmd"), []byte(text), 0o755))
	}
	comspec := os.Getenv("ComSpec")
	type way struct {
		name string
		line func(program string, extra []string, file string) string
	}
	quoted := func(words []string) string {
		line := ""
		for _, word := range words {
			line += ` "` + word + `"`
		}
		return line
	}
	ways := []way{
		{`cmd /d /s /c ""program" "arg" "file""`, func(program string, extra []string, file string) string {
			return `cmd.exe /d /s /c ""` + program + `"` + quoted(extra) + ` "` + file + `""`
		}},
		{`cmd /d /s /c ""program" "arg" "%XP_SPIKE_FILE%""`, func(program string, extra []string, _ string) string {
			return `cmd.exe /d /s /c ""` + program + `"` + quoted(extra) + ` "%XP_SPIKE_FILE%""`
		}},
		{`cmd /d /v:off /s /c ""program" "arg" "%XP_SPIKE_FILE%""`, func(program string, extra []string, _ string) string {
			return `cmd.exe /d /v:off /s /c ""` + program + `"` + quoted(extra) + ` "%XP_SPIKE_FILE%""`
		}},
	}
	names := []string{"plain.md", "two words.md", "it's.md", "a&whoami.md", "x;y.md", "$(1+1).md", "`tick.md", "%OS%.md", "%PATH%.md", "100%.md", "[b].md",
		"caret^.md", "(paren).md", "comma,name.md", "@{x}.md", "#hash.md", "-dash.md", "two  spaces'and quote.md", "bang!.md", "equals=.md", "a&b c%d^e.md", "é ünï.md"}
	folders := []string{filepath.Join(base, "plain-files"), filepath.Join(base, "files of the person"), filepath.Join(base, "R&D 100% (x)")}
	programs := map[string]string{"shim in a folder without a space": filepath.Join(plain, "fakecode.cmd"), "shim in a folder with a space": filepath.Join(spaced, "fakecode.cmd")}
	run := func(line, file string, exit int) (called, int, error) {
		out := filepath.Join(os.TempDir(), fmt.Sprintf("cmd-args-%d.json", time.Now().UnixNano()))
		cmd := &exec.Cmd{Path: comspec, SysProcAttr: &syscall.SysProcAttr{CmdLine: line}}
		cmd.Env = append(os.Environ(), "SPIKE_ARGS_OUT="+out, "XP_SPIKE_FILE="+file, fmt.Sprint("SPIKE_EXIT=", exit))
		err := cmd.Run()
		var said called
		written, readErr := os.ReadFile(out)
		_ = json.Unmarshal(written, &said)
		_ = os.Remove(out)
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		if readErr != nil {
			said.Args = nil
		}
		return said, code, err
	}
	for _, how := range ways {
		for label, program := range programs {
			right, wrong := 0, 0
			for _, folder := range folders {
				for _, name := range names {
					for _, extra := range [][]string{{"--wait"}, {"-c", "set x=1", "--wait"}} {
						file := filepath.Join(folder, name)
						said, _, err := run(how.line(program, extra, file), file, 0)
						if err == nil && slices.Equal(said.Args, append(append([]string{"--from-cmd"}, extra...), file)) {
							right++
							continue
						}
						wrong++
						say(5, "through-cmd: WRONG way=%q program=%q folder=%q file=%q extra=%q -> %s args=%q", how.name, label, filepath.Base(folder), name, extra, errText(err), said.Args)
					}
				}
			}
			say(5, "through-cmd: SUMMARY way=%q program=%q right=%d wrong=%d", how.name, label, right, wrong)
		}
	}
	file := filepath.Join(folders[1], "plain.md")
	for name := range shims {
		program := filepath.Join(spaced, "shim-"+name+".cmd")
		_, code, err := run(ways[1].line(program, []string{"--wait"}, file), file, 3)
		say(5, "through-cmd: exit status with the shim %q, editor-exits=3 -> %s exit=%d", name, errText(err), code)
		direct := exec.Command(program, "--wait")
		direct.Env = append(os.Environ(), "SPIKE_EXIT=3")
		err = direct.Run()
		say(5, "no-shell: exit status with the shim %q, editor-exits=3 -> %s", name, errText(err))
	}
}
