//go:build !windows

package gitstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/br-arruda/xp-mcp-server/internal/program"
)

// Where there is no /proc, as on macOS, ps lists the processes.
func runningProcesses() ([]process, error) {
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	if len(files) == 0 {
		return listedByPS()
	}
	var running []process
	for _, file := range files {
		// A process that ended meanwhile has no file.
		content, _ := os.ReadFile(file)
		about, isWhole := inStat(string(content))
		if isWhole {
			running = append(running, about)
		}
	}
	return running, nil
}

// inStat reads the number of a process, its name in parentheses, which may hold any letter, its state and the number of
// the one that started it.
func inStat(content string) (process, bool) {
	number, rest, _ := strings.Cut(content, " (")
	end := strings.LastIndex(rest, ") ")
	if end < 0 {
		return process{}, false
	}
	one, state := process{name: rest[:end]}, ""
	_, err := fmt.Sscan(number+rest[end+1:], &one.id, &state, &one.parent)
	return one, err == nil
}

// Each name goes in an option of its own, since all that follows = in one is the title of a column; and with no limit of
// width, which would cut the path of a program short.
func listedByPS() ([]process, error) {
	listed, err := program.Command(context.Background(), "ps", "-A", "-ww", "-o", "pid=", "-o", "ppid=", "-o", "comm=").Output()
	if err != nil {
		return nil, err
	}
	var running []process
	for line := range strings.Lines(string(listed)) {
		var one process
		fields := strings.Fields(line)
		if _, err := fmt.Sscan(line, &one.id, &one.parent); err == nil && len(fields) > 2 {
			one.name = filepath.Base(strings.Join(fields[2:], " "))
			running = append(running, one)
		}
	}
	return running, nil
}

// No signal is sent with 0: the system only says whether the process is there, also when it is of another user.
func lives(process int) bool {
	err := syscall.Kill(process, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
