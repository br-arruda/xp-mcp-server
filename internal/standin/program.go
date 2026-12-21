package standin

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
)

const (
	lingers = "STANDIN_LINGERS_FOR"
	ignores = "STANDIN_IGNORES_THE_ASK_TO_END"
	// noAnswer and notTold are what a stand-in ends with when the test did not answer, or told it nothing.
	noAnswer = 99
	notTold  = 98
)

// Run is the whole of the program of a stand-in, and answers the status that it ends with.
func Run() int {
	if lasts, err := time.ParseDuration(os.Getenv(lingers)); err == nil {
		if os.Getenv(ignores) != "" {
			signal.Ignore(syscall.SIGTERM)
		}
		time.Sleep(lasts)
		return 0
	}
	program, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stand-in:", err)
		return notTold
	}
	status, real := play(program, os.Args, os.Stdout, os.Stderr)
	if real == "" {
		return status
	}
	return become(real, os.Args[1:])
}

// play asks the test about each play whose words the arguments have, the last one told first, and answers the
// status to end with, or the program to become.
func play(program string, argv []string, stdout, stderr io.Writer) (status int, real string) {
	var told told
	content, err := os.ReadFile(toldBeside(program))
	if err == nil {
		err = json.Unmarshal(content, &told)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "stand-in %s: no test told it what to do: %v\n", program, err)
		return notTold, ""
	}
	for at := len(told.Plays) - 1; at >= 0; at-- {
		if !has(argv[1:], told.Plays[at].Words) {
			continue
		}
		end, err := ask(told.Address, told.Plays[at].ID, program, argv, stdout, stderr)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "stand-in %s: the test that put it there did not answer: %v\n", program, err)
			return noAnswer, ""
		}
		if !end.GoOn {
			return end.Exit, ""
		}
	}
	return 0, told.Real
}

// has says whether the words are among the arguments, as words of their own that are neither the first nor the last.
func has(args []string, words string) bool {
	return words == "" || strings.Contains(strings.Join(args, " "), " "+words+" ")
}

func ask(address string, id int, program string, argv []string, stdout, stderr io.Writer) (end order, err error) {
	conn, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		return end, err
	}
	defer func() { _ = conn.Close() }()
	dir, _ := os.Getwd()
	call := called{Play: id, Program: argv[0], Args: argv[1:], Dir: dir, Env: os.Environ(), PID: os.Getpid(), Parent: os.Getppid(),
		AtATerminal: term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()), ReachesATerminal: reachesTheTerminal()}
	say, hear := json.NewEncoder(conn), json.NewDecoder(conn)
	if err := say.Encode(call); err != nil {
		return end, err
	}
	for {
		var told order
		if err := hear.Decode(&told); err != nil {
			return end, err
		}
		var did done
		switch told.Do {
		case doEnd:
			return told, nil
		case doSay:
			to := stdout
			if told.Failed {
				to = stderr
			}
			_, _ = io.WriteString(to, told.Text)
		case doLeave:
			did.PID = leave(program, told.Left)
		}
		if err := say.Encode(did); err != nil {
			return end, err
		}
	}
}

// reachesTheTerminal says whether the terminal of who started all this can still be opened, as an ssh opens it to
// ask for a password.
func reachesTheTerminal() bool {
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = terminal.Close()
	return true
}

// leave starts the program again as one that only lasts, and does not wait for it.
func leave(program string, left Left) (pid int) {
	lasting := exec.Command(program)
	lasting.Env = append(os.Environ(), lingers+"="+left.For.String())
	if left.IgnoringTheAskToEnd {
		lasting.Env = append(lasting.Env, ignores+"=1")
	}
	if !left.Detached {
		lasting.Stdin, lasting.Stdout, lasting.Stderr = os.Stdin, os.Stdout, os.Stderr
	}
	if err := lasting.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "stand-in:", err)
		return 0
	}
	pid = lasting.Process.Pid
	_ = lasting.Process.Release()
	return pid
}
