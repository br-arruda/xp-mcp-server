// Package standin puts a program where a test wants one that the machine does not have, or one that misbehaves. The
// program is the same for every test and every system: each time it is called it asks the test what to do, so what it
// does is written in the test, in Go, and runs in the process of the test.
package standin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const source = "github.com/br-arruda/xp-mcp-server/internal/standin/stand-in"

// run is what the tests of a package share: the program, built once, and what building it needs, as it was before
// any test changed the environment.
var run struct {
	// temporary is where a folder is made for the program, and folder is that one, once a stand-in was built.
	temporary, folder, wd, toolchain string
	ready                            bool
	env                              []string
	build                            sync.Once
	program                          string
	err                              error
}

// Main runs the tests of a package that has stand-ins, or that may reach the records.
func Main(m *testing.M) int {
	return During(m.Run)
}

// During gives the tests, for as long as they run, a home that is not the one of the person, and the stand-ins what
// building them needs, and takes away both.
func During(tests func() int) int {
	// A process that is killed removes nothing, and many tests start one and kill it: only a process that builds a
	// stand-in has a folder outside the ones of its tests.
	defer func() {
		if run.folder != "" {
			_ = os.RemoveAll(run.folder)
		}
	}()
	run.ready, run.temporary, run.env = true, os.TempDir(), os.Environ()
	run.wd, _ = os.Getwd()
	run.toolchain, _ = exec.LookPath("go")
	takeAway, err := makeUpAHome()
	if takeAway != nil {
		defer takeAway()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "making up a home for the tests:", err)
		return 1
	}
	return tests()
}

// Go is a command of go in the environment of the machine, whose home has the caches that a build needs.
func Go(args ...string) *exec.Cmd {
	command := exec.Command(run.toolchain, args...)
	command.Env = run.env
	return command
}

func built() (string, error) {
	run.build.Do(func() {
		if !run.ready {
			run.err = errors.New("a stand-in needs the TestMain of the package to run its tests through standin.Main")
			return
		}
		if run.toolchain == "" {
			run.err = errors.New("a stand-in is built by go, which was not found when the tests started")
			return
		}
		if run.folder, run.err = os.MkdirTemp(run.temporary, "standin"); run.err != nil {
			return
		}
		run.program = filepath.Join(run.folder, Named("standin"))
		// Without the tables of a debugger: the program is copied for each stand-in.
		build := Go("build", "-ldflags=-s -w", "-o", run.program, source)
		build.Dir = run.wd
		if output, err := build.CombinedOutput(); err != nil {
			run.err = fmt.Errorf("building the stand-in: %w\n%s", err, output)
		}
	})
	return run.program, run.err
}

// Named answers the name, or the path, by which the system runs a program.
func Named(program string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(program, ".exe") {
		return program + ".exe"
	}
	return program
}

// Then is what a stand-in does after a play.
type Then struct {
	exit int
	goOn bool
}

// GoOn is to go on to the next play, then to the program that the stand-in is put before, and with neither to end well.
var GoOn = Then{goOn: true}

// Exit is to end at once with the status.
func Exit(status int) Then { return Then{exit: status} }

// Play is what a test does when its stand-in is called. It runs in the process of the test, outside the goroutine of
// the test, while the stand-in waits.
type Play func(*Call) Then

// Call is one call of a stand-in.
type Call struct {
	// Program is the name or the path that it was called by.
	Program string
	Args    []string
	Dir     string
	Env     []string
	// PID is the process of the stand-in, and Parent the one that called it.
	PID, Parent int
	// AtATerminal says that its input and its output are a terminal.
	AtATerminal bool
	// ReachesATerminal says that it can open the terminal of who started all this, whatever its input and output are.
	ReachesATerminal bool

	conn net.Conn
	say  *json.Encoder
	hear *json.Decoder
	gone bool
	// left is told each process that the stand-in left behind.
	left func(pid int)
}

// Getenv answers a variable of the environment of the stand-in.
func (c *Call) Getenv(name string) string {
	return variable(c.Env, name, runtime.GOOS == "windows")
}

// variable answers the last value that the environment gives the name: Windows names its PATH `Path`, and takes both.
func variable(env []string, name string, inAnyCase bool) string {
	for at := len(env) - 1; at >= 0; at-- {
		given, value, found := strings.Cut(env[at], "=")
		if found && (given == name || inAnyCase && strings.EqualFold(given, name)) {
			return value
		}
	}
	return ""
}

// Path answers the whole path of a file that the stand-in was given as an argument, from the folder where it was called.
func (c *Call) Path(given string) string {
	if filepath.IsAbs(given) {
		return given
	}
	return filepath.Join(c.Dir, given)
}

// Run has the stand-in run a command where it was called, with its environment, and answers what the command said.
// The stand-in starts it, so that what ends a program and all that it started ends this too.
func (c *Call) Run(name string, args ...string) (said string, err error) {
	did := c.tell(order{Do: doRun, Program: c.found(name), Args: args})
	switch {
	case c.gone:
		return "", errors.New("the stand-in is gone")
	case did.Failed != "":
		return did.Text, errors.New(did.Failed)
	}
	return did.Text, nil
}

// found answers the program of that name in the PATH of the stand-in, which may not be the one of the test.
func (c *Call) found(name string) string {
	if strings.ContainsAny(name, `/\`) {
		return name
	}
	for _, folder := range filepath.SplitList(c.Getenv("PATH")) {
		path := filepath.Join(folder, Named(name))
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0) {
			return path
		}
	}
	return name
}

// Say writes to the output of the stand-in.
func (c *Call) Say(text string) { c.tell(order{Do: doSay, Text: text}) }

// Complain writes to the error output of the stand-in.
func (c *Call) Complain(text string) { c.tell(order{Do: doSay, Text: text, Failed: true}) }

// ReadInput answers all that the stand-in is given to read, which the program that it becomes is then given.
func (c *Call) ReadInput() string { return c.tell(order{Do: doRead}).Text }

// LeaveBehind makes the stand-in start a process that it does not wait for, and answers its number.
func (c *Call) LeaveBehind(left Left) (pid int) {
	pid = c.tell(order{Do: doLeave, Left: left}).PID
	if pid != 0 {
		c.left(pid)
	}
	return pid
}

// A stand-in that is gone answers nothing, and the play goes on without it as a shell that was killed does not.
func (c *Call) tell(told order) (did done) {
	if c.say.Encode(told) != nil || c.hear.Decode(&did) != nil {
		c.gone = true
	}
	return did
}

// Sleep holds the stand-in for that long, and answers false as soon as it is gone.
func (c *Call) Sleep(lasts time.Duration) (whole bool) {
	_ = c.conn.SetReadDeadline(time.Now().Add(lasts))
	defer func() { _ = c.conn.SetReadDeadline(time.Time{}) }()
	c.read()
	return !c.gone
}

// UntilItIsGone holds the stand-in until something ends it.
func (c *Call) UntilItIsGone() { c.read() }

// Gone says whether the stand-in was found gone when it was last held or told something: what a play does after
// that, the program that was killed would not have done.
func (c *Call) Gone() bool { return c.gone }

// A stand-in says nothing that it was not asked, so a read ends at its limit or when the stand-in is gone.
func (c *Call) read() {
	if _, err := io.ReadAll(c.conn); !errors.Is(err, os.ErrDeadlineExceeded) {
		c.gone = true
	}
}

// StandIn is a program that a test put somewhere.
type StandIn struct {
	// fail ends the test that put it; what the TestMain of a package put has no test to end.
	fail func(...any)

	mu       sync.Mutex
	path     string
	told     told
	plays    map[int]Play
	listener net.Listener
	calls    map[net.Conn]bool
	playing  sync.WaitGroup
	// left are the processes that its calls left behind, each found while it surely lived: a number alone may be of
	// another process by the time the test ends.
	left []*os.Process
}

// Put puts at the path, with what the system adds to the name of a program, a stand-in that does nothing and ends well.
func Put(t testing.TB, path string) *StandIn {
	t.Helper()
	s, err := put(path)
	if err != nil {
		t.Fatal(err)
	}
	s.fail = t.Fatal
	t.Cleanup(s.Close)
	return s
}

// Program puts at the path a stand-in that does the play each time it is called, and answers its path.
func Program(t testing.TB, path string, play Play) string {
	t.Helper()
	s := Put(t, path)
	s.When("", play)
	return s.Path()
}

// OutsideATest is Program for what the TestMain of a package puts for all of its tests.
func OutsideATest(path string, play Play) (program string, stop func(), err error) {
	s, err := put(path)
	if err != nil {
		return "", nil, err
	}
	if _, err := s.when("", play); err != nil {
		s.Close()
		return "", nil, err
	}
	return s.path, s.Close, nil
}

func put(path string) (*StandIn, error) {
	program, err := built()
	if err != nil {
		return nil, err
	}
	s := &StandIn{path: Named(path), plays: map[int]Play{}, calls: map[net.Conn]bool{}, fail: func(reason ...any) { panic(fmt.Sprint(reason...)) }}
	if err := errors.Join(copyProgram(program, s.path), s.tell()); err != nil {
		return nil, err
	}
	return s, nil
}

// The stand-in is a file of its own, and not a link to the one that was built: xp knows a program that was replaced
// by its file, and Windows takes away no name of a file while a process runs from another name of it.
func copyProgram(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	// A process that starts while the copy is open for writing holds it open for a moment, and the system runs no
	// file that is open for writing.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(to, content, 0o700)
}

// tell is called with the lock held, or before any other can see the stand-in. A stand-in that is called meanwhile
// reads the file whole, as it was or as it is.
func (s *StandIn) tell() error {
	content, err := json.Marshal(s.told)
	if err != nil {
		return err
	}
	file := toldBeside(s.path)
	return errors.Join(os.WriteFile(file+".next", content, 0o600), os.Rename(file+".next", file))
}

// Path answers where the stand-in is, with what the system added to its name.
func (s *StandIn) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

// Before makes the stand-in become the program after its plays, with the same arguments.
func (s *StandIn) Before(real string) *StandIn {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.told.Real = real
	if err := s.tell(); err != nil {
		s.fail(err)
	}
	return s
}

// MoveTo puts the stand-in at another path as an installation puts a release: over what is there, by a rename.
func (s *StandIn) MoveTo(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	to := Named(path)
	// What it is told goes first, so that the program is never there without it.
	if err := errors.Join(os.Rename(toldBeside(s.path), toldBeside(to)), os.Rename(s.path, to)); err != nil {
		s.fail(err)
	}
	s.path = to
}

// When makes the stand-in do the play each time that its arguments have the words, as arguments of their own that
// are neither the first nor the last; with no words, each time. Of the plays of one call the last one told comes
// first. Two calls at one time run their plays at one time.
func (s *StandIn) When(words string, play Play) (forget func()) {
	id, err := s.when(words, play)
	if err != nil {
		s.fail(err)
	}
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.plays, id)
		s.told.Plays = slices.DeleteFunc(s.told.Plays, func(told cue) bool { return told.ID == id })
		if err := s.tell(); err != nil {
			s.fail(err)
		}
	}
}

// One count for every stand-in of the process: a stand-in that outlives its test finds no play of another test at
// the address that the system gave again.
var plays atomic.Int64

func (s *StandIn) when(words string, play Play) (id int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		if s.listener, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return 0, err
		}
		s.told.Address = s.listener.Addr().String()
		go s.serve(s.listener)
	}
	id = int(plays.Add(1))
	s.plays[id] = play
	s.told.Plays = append(s.told.Plays, cue{ID: id, Words: words})
	return id, s.tell()
}

func (s *StandIn) serve(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go s.answer(conn)
	}
}

func (s *StandIn) answer(conn net.Conn) {
	call := Call{conn: conn, say: json.NewEncoder(conn), hear: json.NewDecoder(conn), left: func(pid int) {
		if process, err := os.FindProcess(pid); err == nil {
			s.mu.Lock()
			s.left = append(s.left, process)
			s.mu.Unlock()
		}
	}}
	var told called
	err := call.hear.Decode(&told)
	s.mu.Lock()
	play, known := s.plays[told.Play]
	open := s.calls != nil
	if open {
		s.calls[conn] = true
		s.playing.Add(1)
	}
	s.mu.Unlock()
	defer func() {
		_ = conn.Close()
		s.mu.Lock()
		delete(s.calls, conn)
		s.mu.Unlock()
		if open {
			s.playing.Done()
		}
	}()
	if err != nil || !known || !open {
		return
	}
	call.Program, call.Args, call.Dir, call.Env = told.Program, told.Args, told.Dir, told.Env
	call.PID, call.Parent, call.AtATerminal, call.ReachesATerminal = told.PID, told.Parent, told.AtATerminal, told.ReachesATerminal
	then := play(&call)
	_ = call.say.Encode(order{Do: doEnd, Exit: then.exit, GoOn: then.goOn})
}

// Close ends the calls that still wait for a play, waits for the plays that still run, ends what its calls left
// behind, and makes each later call fail: the stand-in of a test that is over is no program of the next one, and
// nothing of it is at work when its folder goes.
func (s *StandIn) Close() {
	s.mu.Lock()
	if s.listener != nil {
		_ = s.listener.Close()
	}
	for conn := range s.calls {
		_ = conn.Close()
	}
	s.calls = nil
	s.mu.Unlock()
	// A play that went on after this would fail a test that ended, or write where the folders of the test were.
	s.playing.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, process := range s.left {
		_ = process.Kill()
		_ = process.Release()
	}
	s.left = nil
	endWhatStillRuns(s.path)
}
