package server_test

import (
	"path/filepath"
	"testing"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/gittest"
)

func TestReadDocumentsListsTheDocumentsAndWithANameReadsOneSayingFromWhichBranch(t *testing.T) {
	session, checkout := newSessionIn(t)
	gittest.Git(t, checkout, "checkout", "--quiet", "-b", "feature-b")
	gittest.WriteFile(t, filepath.Join(checkout, "docs", "contract.md"), "# Contract\n\nThe rules.\n")

	var listed, read core.Documents
	callTool(t, session, "read_documents", map[string]any{}, &listed)
	callTool(t, session, "read_documents", map[string]any{"name": "contract"}, &read)

	gittest.WriteFile(t, filepath.Join(checkout, "docs", "decisions", "ADR-006-mail.md"), "# Mail\n")
	for _, number := range []any{6, "6", "ADR-006"} {
		var decision core.Documents
		callTool(t, session, "read_documents", map[string]any{"name": number}, &decision)
		if len(decision.Documents) != 1 || decision.Documents[0].Text != "# Mail\n" {
			t.Errorf("read_documents(%v) answered %+v, want the decision 6", number, decision)
		}
	}
	if len(listed.Documents) != 1 || listed.Documents[0].Title != "Contract" || listed.Documents[0].Text != "" || len(listed.Missing) != 2 {
		t.Errorf("read_documents answered %+v, want the contract without its text, and the two places with nothing", listed)
	}
	if len(read.Documents) != 1 || read.Documents[0].Text != "# Contract\n\nThe rules.\n" || read.Branch != "feature-b" || read.Folder == "" {
		t.Errorf("read_documents(contract) answered %+v, want its text, and the folder and the branch", read)
	}
}
