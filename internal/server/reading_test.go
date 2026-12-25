package server_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/xp-mcp-server/internal/gittest"
	"github.com/br-arruda/xp-mcp-server/internal/standin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAToolThatReadsAnswersWithTheLastCommitAndSaysSoWhileAnotherIsInTheMiddleOfAWrite(t *testing.T) {
	session, checkout := newSessionIn(t)
	version := readItem(t, session, 1).Version
	stopped, let, ended := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	gittest.BeforeGit(t, "commit --quiet", func(call *standin.Call) standin.Then {
		close(stopped)
		for call.Sleep(10 * time.Millisecond) {
			select {
			case <-let:
				return standin.GoOn
			default:
			}
		}
		return standin.Exit(1)
	})
	go func() {
		_, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "change_item", Arguments: map[string]any{"number": 1, "version": version, "title": "Half"},
		})
		ended <- err
	}()
	<-stopped
	other := connect(t, checkout)
	var read struct {
		Title   string   `json:"title"`
		Notices []string `json:"reading_notices"`
	}

	callTool(t, other, "read_item", map[string]any{"number": 1}, &read)
	refusal := callToolError(t, other, "read_item", map[string]any{"number": 9})

	says := []string{"a write is in course in the records", "(change_item of xp mcp in acme/sample/feature-a) has held the lock"}
	for _, part := range says {
		if read.Title != "Only" || len(read.Notices) != 1 || !strings.Contains(read.Notices[0], part) {
			t.Errorf("read_item returned %+v, want the item as it was last committed and a notice with %q", read, part)
		}
		if !strings.Contains(refusal, part) {
			t.Errorf("the refusal of read_item is %q, want %q in it", refusal, part)
		}
	}
	close(let)
	if err := <-ended; err != nil {
		t.Error(err)
	}
}
