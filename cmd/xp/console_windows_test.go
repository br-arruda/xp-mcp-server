package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// console opens the output of the console of the test, and gives it one where the tests run with none.
func console(t *testing.T) *os.File {
	t.Helper()
	file, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		if made, _, reason := windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call(); made == 0 {
			t.Fatalf("no console could be opened (%v) or made (%v)", err, reason)
		}
		if file, err = os.OpenFile("CONOUT$", os.O_RDWR, 0); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestAConsoleThatDidNotObeyTheSequencesIsMadeToObeyThem(t *testing.T) {
	file := console(t)
	handle := windows.Handle(file.Fd())
	var before uint32
	if err := windows.GetConsoleMode(handle, &before); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.SetConsoleMode(handle, before) })
	if err := windows.SetConsoleMode(handle, before&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		t.Fatal(err)
	}

	if !obeysSequences(file) {
		t.Fatal("a console is said not to obey the sequences of a terminal")
	}

	var after uint32
	if err := windows.GetConsoleMode(handle, &after); err != nil {
		t.Fatal(err)
	}
	if after&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 || after&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != before&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING {
		t.Errorf("the mode of the console went from %#x to %#x, want only the sequences of a terminal turned on", before, after)
	}
	if !obeysSequences(file) {
		t.Error("a console that already obeys the sequences is said not to")
	}
}

// noConsoles answers what a program may have as its input or its output besides a console.
func noConsoles(t *testing.T) map[string]*os.File {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = read.Close(), write.Close() })
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	return map[string]*os.File{"a file": file, "a pipe": write, "the null device": null}
}

func TestWhatIsNoConsoleObeysNoSequences(t *testing.T) {
	for name, one := range noConsoles(t) {
		if obeysSequences(one) {
			t.Errorf("%s is said to obey the sequences of a terminal", name)
		}
	}
}

func TestOnlyAConsoleIsTheDeviceOfAPerson(t *testing.T) {
	output := console(t)
	input, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	for name, one := range map[string]*os.File{"the output of a console": output, "the input of a console": input} {
		if !isDeviceOfAPerson(one) {
			t.Errorf("%s is said not to be the device of a person", name)
		}
	}
	for name, one := range noConsoles(t) {
		if isDeviceOfAPerson(one) {
			t.Errorf("%s is said to be the device of a person", name)
		}
	}
}
