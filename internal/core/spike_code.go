package core

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/br-arruda/xp-mcp-server/internal/records"
)

// SpikeCode says where the code of a spike is, and the command that opens it in a terminal.
type SpikeCode struct {
	Folder string `json:"folder"`
	Open   string `json:"open"`
}

// codeOf answers nothing for a spike with no code.
func (w Workspace) codeOf(held records.Item) *SpikeCode {
	if held.Type != spikeType {
		return nil
	}
	report := w.pathOf(held.Path)
	folder := filepath.Dir(report)
	if !hasFileBeside(folder, report) {
		return nil
	}
	return &SpikeCode{Folder: folder, Open: "cd " + inShell(folder)}
}

func hasFileBeside(folder, report string) bool {
	found := false
	_ = filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || file == report {
			return err
		}
		found = true
		return filepath.SkipAll
	})
	return found
}

var needsNoQuotes = regexp.MustCompile(`^[\w./+-]+$`)

func inShell(text string) string {
	if needsNoQuotes.MatchString(text) {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
