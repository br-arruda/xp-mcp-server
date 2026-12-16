package server

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// answers are those that were not sent yet, by the call that each is for. Only after it is sent does the
// assistant have the notices in it.
type answers struct {
	sending  sync.Mutex
	adding   sync.Mutex
	awaiting map[string]core.Workspace
}

func nameOf(id jsonrpc.ID) string {
	name, _ := json.Marshal(id.Raw())
	return string(name)
}

func (a *answers) add(id jsonrpc.ID, workspace core.Workspace) {
	a.adding.Lock()
	defer a.adding.Unlock()
	a.awaiting[nameOf(id)] = workspace
}

func (a *answers) take(message []byte) (core.Workspace, bool) {
	var sent struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if json.Unmarshal(message, &sent) != nil || sent.Method != "" {
		return core.Workspace{}, false
	}
	name := string(bytes.TrimSpace(sent.ID))
	a.adding.Lock()
	defer a.adding.Unlock()
	workspace, found := a.awaiting[name]
	delete(a.awaiting, name)
	return workspace, found
}

// wait keeps a call that comes right after an answer from giving again what that one told.
func (a *answers) wait() {
	a.sending.Lock()
	defer a.sending.Unlock()
}

// Over answers the transport that reads the calls and writes the answers, one in each line.
func (s *Server) Over(in io.ReadCloser, out io.Writer) mcp.Transport {
	return &mcp.IOTransport{Reader: in, Writer: telling{out, s.answers}}
}

// telling gets each message in one Write.
type telling struct {
	out     io.Writer
	answers *answers
}

func (t telling) Write(message []byte) (int, error) {
	t.answers.sending.Lock()
	defer t.answers.sending.Unlock()
	written, err := t.out.Write(message)
	if workspace, found := t.answers.take(message); found && err == nil {
		// What could not be forgotten is told again by the next answer.
		_ = workspace.Told()
	}
	return written, err
}

func (telling) Close() error { return nil }
