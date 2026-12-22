package program

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// self is the binary that this run was started from, which an installation may replace while a server runs.
type self struct {
	path, build string
	reading     sync.Mutex
	seen        os.FileInfo
	// asking is true while one answer waits for the new binary, so that the others do not.
	asking bool
	// replacedBy is the build that the file at path said it is when it was last asked, empty when it is this one.
	replacedBy string
}

var watched atomic.Pointer[self]

// WatchSelf makes the notices say when the file at path, which this run was started from as the given build,
// becomes another build. Only a server runs long enough for that.
func WatchSelf(path, build string) {
	seen, _ := os.Stat(path)
	watched.Store(&self{path: path, build: build, seen: seen})
}

// askedTimeout bounds what a binary that does not answer costs the answer that asks it; waitDelay is how long what
// it started may still hold its output open after it is stopped.
var askedTimeout = 5 * time.Second

const waitDelay = 500 * time.Millisecond

// notice asks the file for its build only when it is no longer the one seen last, so that each answer costs one stat.
func (s *self) notice() string {
	now, err := os.Stat(s.path)
	if err != nil {
		return ""
	}
	s.reading.Lock()
	toAsk := !s.asking && (s.seen == nil || !os.SameFile(s.seen, now) || !s.seen.ModTime().Equal(now.ModTime()) || s.seen.Size() != now.Size())
	s.asking = s.asking || toAsk
	replacedBy := s.replacedBy
	s.reading.Unlock()
	if toAsk {
		replacedBy = s.buildAt()
		s.reading.Lock()
		s.seen, s.replacedBy, s.asking = now, replacedBy, false
		s.reading.Unlock()
	}
	if replacedBy == "" {
		return ""
	}
	name := system.ProgramName(s.path)
	return "this server runs " + name + " " + s.build + ", and " + s.path + ", which it was started from, is now " + name + " " + replacedBy +
		"; restart the assistant to use the new one"
}

func askedForItsVersion(ctx context.Context, path string) *exec.Cmd {
	asked := withNoWindow(exec.CommandContext(ctx, path, "--version"))
	asked.WaitDelay = waitDelay
	return asked
}

// buildAt answers the build that xp --version says, between the name it was called by and the model it writes; a
// file that does not answer is taken for this build until it changes again.
func (s *self) buildAt() string {
	ctx, cancel := context.WithTimeout(context.Background(), askedTimeout)
	defer cancel()
	output, err := askedForItsVersion(ctx, s.path).Output()
	if err != nil {
		return ""
	}
	_, said, _ := strings.Cut(strings.TrimSpace(string(output)), " ")
	build, _, _ := strings.Cut(said, ", which ")
	if build == "" || build == s.build {
		return ""
	}
	return build
}
