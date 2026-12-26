package main_test

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// The terminal of the tests is so wide and so tall that it breaks no line and rolls none away, so what is read of it
// is what xp wrote, line by line, also where a console lays it out again.
const columnsOfATest, rowsOfATest = 1000, 250

// A run of xp that never ends fails its test with what was seen, and not the tests of the whole package at their limit.
const limitAtATerminal = 2 * time.Minute

// A program that xp left behind may hold the terminal after xp ended: what it still writes is not waited for.
const afterTheEnd = 5 * time.Second

// consoleRepaints says that between xp and who reads there is a console that keeps a screen of its own and paints it
// again, as the one of Windows does. What it sends is not what xp wrote: only its screen says what a person sees.
var consoleRepaints = runtime.GOOS == "windows"

// atTerminal is the built xp at a pseudo-terminal of the system.
type atTerminal struct {
	t        *testing.T
	args     string
	terminal *pseudoTerminal
	// reading guards what was sent and what reads it.
	reading sync.Mutex
	sent    bytes.Buffer
	screen  *screen
	// What the screen answers to the console, to be typed.
	answers string
	// reads answers the keys that the person presses for what the screen shows now.
	reads       func(shown string) (keys string)
	nothingMore chan struct{}
	// No key is pressed after the terminal was closed. Nothing waits for a key that is being pressed: the terminal
	// takes it only when the program reads, which it may never do.
	closed atomic.Bool
}

// startAtATerminal starts the built xp with a new pseudo-terminal as its input, its output and its error output, or
// only as its outputs, with the null device as its input. A machine that cannot give the terminal fails the test: a
// test that was skipped would say nothing of what it proves.
func startAtATerminal(t *testing.T, checkout, args string, columns, rows int, outputOnly bool, reads func(shown string) (keys string)) *atTerminal {
	t.Helper()
	cmd := exec.Command(binary, strings.Fields(args)...)
	cmd.Dir = checkout
	terminal, err := openPseudoTerminal(cmd, columns, rows, outputOnly)
	if err != nil {
		t.Fatalf("this test needs a terminal, and the system gave it none: %v", err)
	}
	at := &atTerminal{t: t, args: args, terminal: terminal, screen: newScreen(columns, rows), reads: reads, nothingMore: make(chan struct{})}
	if consoleRepaints {
		at.screen.answer = func(answer string) { at.answers += answer }
	}
	go at.read()
	return at
}

func (a *atTerminal) read() {
	defer close(a.nothingMore)
	part := make([]byte, 32*1024)
	for {
		n, err := a.terminal.Read(part)
		a.reading.Lock()
		a.sent.Write(part[:n])
		_, _ = a.screen.Write(part[:n])
		keys := a.answers
		a.answers = ""
		if a.reads != nil && n > 0 {
			keys += a.reads(a.screen.text())
		}
		a.reading.Unlock()
		a.types(keys)
		if err != nil {
			return
		}
	}
}

// types presses the keys. The Enter of a console is the carriage return alone.
func (a *atTerminal) types(keys string) {
	if consoleRepaints {
		keys = strings.ReplaceAll(keys, "\n", "\r")
	}
	if keys != "" && !a.closed.Load() {
		_, _ = io.WriteString(a.terminal, keys)
	}
}

// typesAll types what the person has to say, and then what says at a terminal that there is no more.
func (a *atTerminal) typesAll(person io.Reader) {
	keys := make([]byte, 1024)
	for {
		n, err := person.Read(keys)
		a.types(string(keys[:n]))
		if err != nil {
			a.types(endOfInput)
			return
		}
	}
}

// ends waits for xp to end, and then for what the terminal still has to send. A run that passes the limit fails the test.
func (a *atTerminal) ends(limit time.Duration) (status int) {
	a.t.Helper()
	status, err := a.waits(limit)
	if err != nil {
		a.t.Fatal(err)
	}
	return status
}

func (a *atTerminal) waits(limit time.Duration) (status int, err error) {
	type end struct {
		status int
		err    error
	}
	ended := make(chan end, 1)
	go func() {
		status, err := a.terminal.wait()
		ended <- end{status, err}
	}()
	select {
	case last := <-ended:
		a.hangUp()
		return last.status, last.err
	case <-time.After(limit):
		a.terminal.kill()
		<-ended
		a.hangUp()
		return 0, fmt.Errorf("xp %s at a terminal did not end in %s; what was seen is\n%s", a.args, limit, a.seen())
	}
}

func (a *atTerminal) hangUp() {
	a.terminal.hangUp()
	select {
	case <-a.nothingMore:
	case <-time.After(afterTheEnd):
	}
	a.closed.Store(true)
	a.terminal.close()
}

// seen answers what xp wrote where the terminal passes it on as it is, with the line ends as xp wrote them, and what
// the screen shows where a console painted it.
func (a *atTerminal) seen() string {
	a.reading.Lock()
	defer a.reading.Unlock()
	if consoleRepaints {
		return a.screen.text()
	}
	return asWritten(a.sent.String())
}

var endOfLineAtATerminal = regexp.MustCompile(`\r+\n`)

// asWritten answers what xp wrote, from what the terminal sent. A terminal of BSD shows the end of the input as ^D and
// steps back over it, which the one of Linux does not show, and the one of macOS sends the carriage return of a line
// twice when it is full just after the first.
func asWritten(sent string) string {
	return strings.Replace(endOfLineAtATerminal.ReplaceAllString(sent, "\n"), "^D\b\b", "", 1)
}

func TestWhatATerminalSentIsReadAsItWasWritten(t *testing.T) {
	for sent, want := range map[string]string{
		"one\r\ntwo\r\n":        "one\ntwo\n",
		"one\r\r\ntwo\r\n":      "one\ntwo\n",
		"one\r\n^D\b\btwo\r\n":  "one\ntwo\n",
		"10%\r20%\r\n\r\nthree": "10%\r20%\n\nthree",
	} {
		if read := asWritten(sent); read != want {
			t.Errorf("%q was read as %q, want %q", sent, read, want)
		}
	}
}

// asAtATerminal answers a text as it is read of the terminal of the tests. Where a console paints it, a tab is the
// spaces up to its column and no space ends a line.
func asAtATerminal(text string) string {
	if !consoleRepaints {
		return text
	}
	screen := newScreen(columnsOfATest, rowsOfATest)
	_, _ = screen.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	return screen.text()
}

// atATerminal runs the built xp at a pseudo-terminal where the person types the answers and then says that there is no
// more, and answers all that is seen there.
func atATerminal(t *testing.T, checkout, answers, args string) (seen string, status int) {
	t.Helper()
	return atATerminalWith(t, checkout, strings.NewReader(answers), args)
}

func atATerminalWith(t *testing.T, checkout string, person io.Reader, args string) (seen string, status int) {
	t.Helper()
	at := startAtATerminal(t, checkout, args, columnsOfATest, rowsOfATest, false, nil)
	go at.typesAll(person)
	status = at.ends(limitAtATerminal)
	return at.seen(), status
}

// atATerminalWithNoInput runs the built xp with the terminal as its outputs and the null device as its input, as a
// person does who gives it the input of a program.
func atATerminalWithNoInput(t *testing.T, checkout, args string) (seen string, status int) {
	t.Helper()
	at := startAtATerminal(t, checkout, args, columnsOfATest, rowsOfATest, true, nil)
	status = at.ends(limitAtATerminal)
	return at.seen(), status
}

// atAScreen runs the built xp at a terminal of 80 columns and 24 rows, where a person presses the keys of each answer
// only when the text that comes before it is on the screen.
func atAScreen(t *testing.T, checkout, args string, answers ...[2]string) (status int) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	at := startAtATerminal(t, checkout, args, 80, 24, false, func(shown string) (keys string) {
		if len(answers) > 0 && strings.Contains(ansi.Strip(shown), answers[0][0]) {
			keys, answers = answers[0][1], answers[1:]
		}
		return keys
	})
	status = at.ends(20 * time.Second)
	at.reading.Lock()
	defer at.reading.Unlock()
	if len(answers) > 0 {
		t.Fatalf("xp %s ended with %q not answered; the screen has\n%s", args, answers, at.screen.text())
	}
	return status
}
