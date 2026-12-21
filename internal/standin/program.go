package standin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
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
	return call(program, os.Args, &streams{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr}, become)
}

// call does what the test told for a call of the program, and ends with a status or as the real program does.
func call(program string, argv []string, its *streams, become func(program string, args []string) int) int {
	// Called through a link, some systems answer the path of the link, and what the test told is beside the program.
	if _, err := os.Stat(toldBeside(program)); err != nil {
		if linked, err := filepath.EvalSymlinks(program); err == nil {
			program = linked
		}
	}
	end := play(program, argv, its)
	switch {
	case end.real == "":
		return end.status
	case its.read != nil:
		return runInItsPlace(end.real, argv[1:], &streams{stdin: bytes.NewReader(its.read), stdout: its.stdout, stderr: its.stderr})
	}
	return become(end.real, argv[1:])
}

// ending is how what the test told ends: with a status, or as the real program.
type ending struct {
	status int
	real   string
}

// runInItsPlace runs the program and answers the status that it ended with.
func runInItsPlace(program string, args []string, its *streams) int {
	cmd := exec.Command(program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = its.stdin, its.stdout, its.stderr
	err := cmd.Run()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		_, _ = fmt.Fprintln(its.stderr, "stand-in:", err)
		return notTold
	}
	return cmd.ProcessState.ExitCode()
}

// play asks the test about each play whose words the arguments have, the last one told first.
func play(program string, argv []string, its *streams) (end ending) {
	var told told
	content, err := os.ReadFile(toldBeside(program))
	if err == nil {
		err = json.Unmarshal(content, &told)
	}
	if err != nil {
		_, _ = fmt.Fprintf(its.stderr, "stand-in %s: no test told it what to do: %v\n", program, err)
		return ending{status: notTold}
	}
	for at := len(told.Plays) - 1; at >= 0; at-- {
		if !has(argv[1:], told.Plays[at].Words) {
			continue
		}
		then, err := ask(told.Address, told.Plays[at].ID, program, argv, its)
		if err != nil {
			_, _ = fmt.Fprintf(its.stderr, "stand-in %s: the test that put it there did not answer: %v\n", program, err)
			return ending{status: noAnswer}
		}
		if !then.GoOn {
			return ending{status: then.Exit}
		}
	}
	return ending{real: told.Real}
}

// streams are the input and the outputs of a stand-in, and what a play read of its input.
type streams struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	read           []byte
}

// has says whether the words are among the arguments, as words of their own that are neither the first nor the last.
func has(args []string, words string) bool {
	return words == "" || strings.Contains(strings.Join(args, " "), " "+words+" ")
}

func ask(address string, id int, program string, argv []string, streams *streams) (end order, err error) {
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
			to := streams.stdout
			if told.Failed {
				to = streams.stderr
			}
			_, _ = io.WriteString(to, told.Text)
		case doRead:
			more, _ := io.ReadAll(streams.stdin)
			streams.read = append(streams.read, more...)
			did.Text = string(more)
		case doLeave:
			did.PID = leave(program, told.Left)
		case doRun:
			did.Text, did.Failed = runForAPlay(told.Program, told.Args)
		}
		if err := say.Encode(did); err != nil {
			return end, err
		}
	}
}

// runForAPlay runs a command, and answers what it said and why it did not end well.
func runForAPlay(program string, args []string) (said, failed string) {
	var complaints bytes.Buffer
	cmd := exec.Command(program, args...)
	cmd.Stderr = &complaints
	out, err := cmd.Output()
	if err != nil {
		failed = strings.TrimSpace(err.Error() + ": " + complaints.String())
	}
	return string(out), failed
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
