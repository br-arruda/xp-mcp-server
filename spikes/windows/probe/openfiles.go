//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// holdFile <mode> <path> <ready-file>: the other program, which has the file open.
func holdFile(args []string) {
	mode, path, ready := args[0], args[1], args[2]
	switch mode {
	case "go-read":
		must(os.Open(path))
	case "go-write":
		must(os.OpenFile(path, os.O_RDWR, 0))
	case "no-sharing":
		must(windows.CreateFile(must(windows.UTF16PtrFromString(path)), windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0))
	case "sharing-all":
		must(windows.CreateFile(must(windows.UTF16PtrFromString(path)), windows.GENERIC_READ,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0))
	case "folder-is-its-working-folder", "is-the-running-program":
	}
	must(0, os.WriteFile(ready, nil, 0o600))
	time.Sleep(time.Minute)
}

func openFiles() {
	base := must(os.MkdirTemp("", "open"))
	modes := []string{"nobody", "go-read", "go-write", "no-sharing", "sharing-all", "folder-is-its-working-folder", "is-the-running-program"}
	type operation struct {
		name string
		do   func(folder, target string) error
	}
	operations := []operation{
		{"read", func(_, target string) error { _, err := os.ReadFile(target); return err }},
		{"write-in-place", func(_, target string) error { return os.WriteFile(target, []byte("new"), 0o600) }},
		{"rename-another-over-it", func(folder, target string) error {
			beside := filepath.Join(folder, "beside")
			must(0, os.WriteFile(beside, []byte("new"), 0o600))
			return os.Rename(beside, target)
		}},
		{"rename-it-away", func(_, target string) error { return os.Rename(target, target+".old") }},
		{"remove", func(_, target string) error {
			err := os.Remove(target)
			if err == nil {
				_, gone := os.Stat(target)
				again := os.WriteFile(target, []byte("again"), 0o600)
				fmt.Printf("    after the removal: stat -> %s; create with the same name -> %s\n", errText(gone), errText(again))
			}
			return err
		}},
		{"rename-its-folder", func(folder, _ string) error { return os.Rename(folder, folder+"-moved") }},
		{"remove-its-folder", func(folder, _ string) error { return os.RemoveAll(folder) }},
	}
	for m, mode := range modes {
		for o, op := range operations {
			folder := filepath.Join(base, fmt.Sprintf("case-%d-%d", m, o))
			target := filepath.Join(folder, "target.exe")
			copyFile(self(), target)
			ready := filepath.Join(base, fmt.Sprintf("ready-%d-%d", m, o))
			var holder *exec.Cmd
			switch mode {
			case "nobody":
			case "is-the-running-program":
				holder = exec.Command(target, "hold-file", mode, target, ready)
			default:
				holder = exec.Command(self(), "hold-file", mode, target, ready)
				if mode == "folder-is-its-working-folder" {
					holder.Dir = folder
				}
			}
			if holder != nil {
				holder.Stdout, holder.Stderr = os.Stdout, os.Stderr
				must(0, holder.Start())
				waitFor("the program that holds the file", 10*time.Second, func() bool { return exists(ready) })
			}
			say(7, "held-by=%s operation=%s -> %s", mode, op.name, errText(op.do(folder, target)))
			if holder != nil {
				_ = holder.Process.Kill()
				_ = holder.Wait()
			}
		}
	}
}
