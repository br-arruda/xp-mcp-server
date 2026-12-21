//go:build windows

package main

import (
	"fmt"
	"os"
	"time"
	"unsafe"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/windows"
)

func terminal() {
	for _, name := range []string{"TERM", "COLORTERM", "TERM_PROGRAM", "WT_SESSION", "NO_COLOR", "CLICOLOR_FORCE", "CI", "ConEmuANSI", "ANSICON", "MSYSTEM", "SHELL", "ComSpec", "PSModulePath", "HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "EDITOR", "VISUAL", "TEMP", "PATHEXT"} {
		value, set := os.LookupEnv(name)
		if name == "PSModulePath" && set {
			value = "(set)"
		}
		say(12, "environment %s set=%v value=%q", name, set, value)
	}
	home, err := os.UserHomeDir()
	say(12, "os.UserHomeDir=%q (%s) os.TempDir=%q", home, errText(err), os.TempDir())
	config, err := os.UserConfigDir()
	say(12, "os.UserConfigDir=%q (%s)", config, errText(err))
	for _, stream := range []struct {
		name string
		file *os.File
	}{{"stdin", os.Stdin}, {"stdout", os.Stdout}, {"stderr", os.Stderr}} {
		kind, _ := windows.GetFileType(windows.Handle(stream.file.Fd()))
		var mode uint32
		modeErr := windows.GetConsoleMode(windows.Handle(stream.file.Fd()), &mode)
		say(12, "%s: file-type=%d (1 disk, 2 character, 3 pipe) GetConsoleMode=%s mode=%#x term.IsTerminal=%v", stream.name, kind, errText(modeErr), mode, term.IsTerminal(stream.file.Fd()))
	}
	for _, device := range []string{"CONIN$", "CONOUT$"} {
		file, err := os.OpenFile(device, os.O_RDWR, 0)
		say(12, "open %s -> %s", device, errText(err))
		if err == nil {
			var mode uint32
			modeErr := windows.GetConsoleMode(windows.Handle(file.Fd()), &mode)
			say(12, "%s: GetConsoleMode=%s mode=%#x term.IsTerminal=%v", device, errText(modeErr), mode, term.IsTerminal(file.Fd()))
			_ = file.Close()
		}
	}
	codePage, _ := windows.GetConsoleCP()
	outputPage, _ := windows.GetConsoleOutputCP()
	say(12, "console code pages: input=%d output=%d ACP=%d", codePage, outputPage, windows.GetACP())
	say(12, "colorprofile.Detect(stdout)=%v colorprofile.Env=%v", colorprofile.Detect(os.Stdout, os.Environ()), colorprofile.Env(os.Environ()))
	type answer struct {
		text string
	}
	asked := make(chan answer, 1)
	started := time.Now()
	go func() {
		color, err := lipgloss.BackgroundColor(os.Stdin, os.Stdout)
		asked <- answer{fmt.Sprintf("color=%v %s", color, errText(err))}
	}()
	select {
	case got := <-asked:
		say(12, "lipgloss.BackgroundColor(stdin, stdout) -> %s after=%v", got.text, time.Since(started).Round(time.Millisecond))
	case <-time.After(10 * time.Second):
		say(12, "lipgloss.BackgroundColor(stdin, stdout) -> no answer in 10s")
	}
}

// console asks the hidden console of the machine what a terminal of a person would be asked.
func console() {
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		say(12, "console: CONIN$ -> %s", errText(err))
		return
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		say(12, "console: CONOUT$ -> %s", errText(err))
		return
	}
	var title [256]uint16
	length, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleTitleW").Call(uintptr(unsafe.Pointer(&title[0])), 256)
	window, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	say(12, "console: title=%q (%d) window-handle-is-zero=%v", windows.UTF16ToString(title[:]), length, window == 0)
	var mode uint32
	_ = windows.GetConsoleMode(windows.Handle(out.Fd()), &mode)
	say(12, "console: output mode=%#x; turning on the escape sequences -> %s", mode, errText(windows.SetConsoleMode(windows.Handle(out.Fd()), mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)))
	say(12, "console: colorprofile.Detect(CONOUT$)=%v", colorprofile.Detect(out, os.Environ()))
	type answer struct{ text string }
	asked := make(chan answer, 1)
	started := time.Now()
	go func() {
		color, err := lipgloss.BackgroundColor(in, out)
		asked <- answer{fmt.Sprintf("color=%v %s", color, errText(err))}
	}()
	select {
	case got := <-asked:
		say(12, "console: lipgloss.BackgroundColor(CONIN$, CONOUT$) -> %s after=%v", got.text, time.Since(started).Round(time.Millisecond))
	case <-time.After(15 * time.Second):
		say(12, "console: lipgloss.BackgroundColor(CONIN$, CONOUT$) -> no answer in 15s (the probe goes on without it)")
	}
	say(12, "console: lipgloss.HasDarkBackground(CONIN$, CONOUT$)=%v", func() string {
		done := make(chan bool, 1)
		go func() { done <- lipgloss.HasDarkBackground(in, out) }()
		select {
		case dark := <-done:
			return fmt.Sprint(dark)
		case <-time.After(15 * time.Second):
			return "no answer in 15s"
		}
	}())
}
