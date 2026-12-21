package lock_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/lock"
)

const (
	heldPath = "LOCK_TEST_HELD_PATH"
	heldMode = "LOCK_TEST_HELD_MODE"
	held     = "held"
)

var modes = map[string]lock.Mode{"Alone": lock.Alone, "Shared": lock.Shared}

func TestHolderProcess(t *testing.T) {
	path := os.Getenv(heldPath)
	if path == "" {
		t.Skip("run only by the tests that need another process")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// A file that nothing uses any more may be closed, and its lock freed, while the process lives.
	defer func() { _ = file.Close() }()
	if err := lock.Try(file, modes[os.Getenv(heldMode)]); err != nil {
		t.Fatal(err)
	}
	fmt.Println(held)
	// The test kills it; left alone, it ends by itself.
	time.Sleep(time.Minute)
}

// holderOf starts another process that holds the lock of the file at path, and answers once it holds it.
func holderOf(t *testing.T, path, mode string) *exec.Cmd {
	t.Helper()
	holder := exec.Command(os.Args[0], "-test.run=^TestHolderProcess$")
	holder.Env = append(os.Environ(), heldPath+"="+path, heldMode+"="+mode)
	var failure bytes.Buffer
	holder.Stderr = &failure
	said, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { kill(holder) })
	lines := bufio.NewScanner(said)
	for lines.Scan() {
		if lines.Text() == held {
			return holder
		}
		failure.WriteString(lines.Text() + "\n")
	}
	t.Fatalf("the other process did not take the lock:\n%s", failure.String())
	return nil
}

func kill(process *exec.Cmd) {
	_ = process.Process.Kill()
	_ = process.Wait()
}

func TestAWaitForALockEndsWhenTheProcessThatHoldsItIsKilled(t *testing.T) {
	for name := range modes {
		t.Run(name, func(t *testing.T) {
			path := lockFileIn(t)
			holder := holderOf(t, path, name)
			mine := opened(t, path, os.O_RDWR)
			if err := lock.Try(mine, lock.Alone); !errors.Is(err, lock.ErrHeld) {
				t.Fatalf("Try(Alone) while another process holds the lock = %v, want ErrHeld", err)
			}
			taken := make(chan error, 1)
			go func() { taken <- lock.Take(mine, lock.Alone) }()
			select {
			case err := <-taken:
				t.Fatalf("Take(Alone) answered %v while the process that holds the lock lives", err)
			case <-time.After(100 * time.Millisecond):
			}

			if err := holder.Process.Kill(); err != nil {
				t.Fatal(err)
			}

			select {
			case err := <-taken:
				if err != nil {
					t.Errorf("Take(Alone) after the holder was killed: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Error("the lock of a process that was killed was not freed in 10 seconds")
			}
		})
	}
}

func TestAFileIsReadAndWrittenWhileAnotherProcessHoldsItsLock(t *testing.T) {
	for name, content := range map[string]string{"S001.md": "# A record\n", "config.toml": "[programs]\n", "xp-lock": ""} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			holderOf(t, path, "Alone")

			read, err := os.ReadFile(path)
			if err != nil || string(read) != content {
				t.Errorf("ReadFile while another process holds the lock = %q, %v, want %q", read, err, content)
			}
			if err := os.WriteFile(path, []byte(content+"more\n"), 0o600); err != nil {
				t.Errorf("WriteFile while another process holds the lock: %v", err)
			}
			read, err = os.ReadFile(path)
			if err != nil || string(read) != content+"more\n" {
				t.Errorf("ReadFile of what was written under the lock of another = %q, %v, want %q", read, err, content+"more\n")
			}
		})
	}
}
