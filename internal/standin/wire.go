package standin

import (
	"strings"
	"time"
)

// told is what a stand-in reads, in the file beside it, each time it is called.
type told struct {
	// Address is where the test listens for its stand-ins.
	Address string `json:"address,omitempty"`
	// Real is the program that the stand-in becomes after its plays.
	Real  string `json:"real,omitempty"`
	Plays []cue  `json:"plays,omitempty"`
}

type cue struct {
	ID    int    `json:"id"`
	Words string `json:"words,omitempty"`
}

// toldBeside is beside the program, by its name without what the system adds to it, so that a rename takes both.
func toldBeside(program string) string {
	return strings.TrimSuffix(program, ".exe") + ".standin"
}

// called is what a stand-in tells the test of the call.
type called struct {
	Play             int      `json:"play"`
	Program          string   `json:"program"`
	Args             []string `json:"args"`
	Dir              string   `json:"dir"`
	Env              []string `json:"env"`
	PID              int      `json:"pid"`
	Parent           int      `json:"parent"`
	AtATerminal      bool     `json:"at_a_terminal"`
	ReachesATerminal bool     `json:"reaches_a_terminal"`
}

const (
	doSay   = "say"
	doRead  = "read"
	doLeave = "leave"
	doRun   = "run"
	doEnd   = "end"
)

// order is what the test tells a stand-in to do in its own process; the last one is how it ends.
type order struct {
	Do      string   `json:"do"`
	Text    string   `json:"text,omitempty"`
	Failed  bool     `json:"failed,omitempty"`
	Left    Left     `json:"left,omitzero"`
	Program string   `json:"program,omitempty"`
	Args    []string `json:"args,omitempty"`
	Exit    int      `json:"exit,omitempty"`
	GoOn    bool     `json:"go_on,omitempty"`
}

// Left is a process that a stand-in leaves behind, as a shell leaves what it started with an ampersand.
type Left struct {
	// For is how long it lives when nothing ends it.
	For time.Duration `json:"for"`
	// IgnoringTheAskToEnd makes it one that only a kill ends.
	IgnoringTheAskToEnd bool `json:"ignoring,omitempty"`
	// Detached takes from it the input and the output of the stand-in.
	Detached bool `json:"detached,omitempty"`
}

type done struct {
	PID  int    `json:"pid,omitempty"`
	Text string `json:"text,omitempty"`
	// Failed is why what the stand-in ran did not end well.
	Failed string `json:"failed,omitempty"`
}
