package program

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// self is the binary that this run was started from, which an installation may replace while a server runs.
type self struct {
	path, build string
	asking      sync.Mutex
	seen        os.FileInfo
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

// askedTimeout bounds what a binary that does not answer costs each answer of the server.
const askedTimeout = 5 * time.Second

// notice asks the file for its build only when it is no longer the one seen last, so that each answer costs one stat.
func (s *self) notice() string {
	s.asking.Lock()
	defer s.asking.Unlock()
	now, err := os.Stat(s.path)
	if err != nil {
		return ""
	}
	if s.seen == nil || !os.SameFile(s.seen, now) || !s.seen.ModTime().Equal(now.ModTime()) || s.seen.Size() != now.Size() {
		s.seen, s.replacedBy = now, s.buildAt()
	}
	if s.replacedBy == "" {
		return ""
	}
	name := filepath.Base(s.path)
	return "this server runs " + name + " " + s.build + ", and " + s.path + ", which it was started from, is now " + name + " " + s.replacedBy +
		"; restart the assistant to use the new one"
}

// buildAt answers the build that xp --version says, between the name it was called by and the model it writes; a
// file that does not answer is taken for this build until it changes again.
func (s *self) buildAt() string {
	ctx, cancel := context.WithTimeout(context.Background(), askedTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, s.path, "--version").Output()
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
