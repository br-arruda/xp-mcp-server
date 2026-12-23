package core

import (
	"io/fs"
	"path"
	"path/filepath"

	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/br-arruda/xp-mcp-server/internal/shell"
	"github.com/br-arruda/xp-mcp-server/internal/system"
)

// SpikeCode says where the code of a spike is, and the command that opens it in a terminal.
type SpikeCode struct {
	// It is whole for the code beside the report, and relative to the root of the repository for the other.
	Folder string `json:"folder,omitempty"`
	// Both are only of the code in the repository of the code, as they were given.
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
	Open   string `json:"open"`
}

// codeOf answers nothing for a spike with no code.
func (w Workspace) codeOf(held records.Item) *SpikeCode {
	if held.Type != spikeType {
		return nil
	}
	if code, isCode := records.ParseCode(held.Code); isCode {
		return &SpikeCode{Folder: code.Folder, Branch: code.Branch, Commit: code.Commit, Open: openCommit(code)}
	}
	report := w.pathOf(held.Path)
	folder := filepath.Dir(report)
	if !hasFileBeside(folder, report) {
		return nil
	}
	return &SpikeCode{Folder: folder, Open: shell.Line("cd", folder)}
}

// A new folder at each time, so that it opens whatever is checked out, from anywhere in the checkout, and again.
func openCommit(code records.Code) string {
	if system.Windows() {
		place := "$d"
		if code.Folder != "" {
			place = "(Join-Path $d " + shell.Word(code.Folder) + ")"
		}
		// Windows PowerShell has no && and no mktemp.
		return "$d = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid()); git worktree add --detach $d " + code.Commit +
			"; if ($?) { cd " + place + " }"
	}
	place := `"$d"`
	if code.Folder != "" {
		place += "/" + shell.Word(code.Folder)
	}
	return `d=$(mktemp -d) && git worktree add --detach "$d" ` + code.Commit + " && cd " + place
}

// editOfCode names the folder when who gave the code did not and the setting tells it.
func editOfCode(project records.Project, held records.Item, given string) records.Edit {
	code, isCode := records.ParseCode(given)
	set := project.Settings.Storage[spikesArtifact]
	if !isCode || code.Folder != "" || set.Storage != storageRepository {
		return records.SetField("code", given)
	}
	code.Folder = path.Join(set.Path, path.Base(path.Dir(held.Path)))
	return records.SetField("code", code.String())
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
