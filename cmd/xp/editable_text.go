package main

import (
	"cmp"
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/br-arruda/xp-mcp-server/internal/core"
)

// editableText opens the editor of the person as xp edit does. The one of huh hides why an editor failed, and loses
// what is saved in one that does not wait.
type editableText struct {
	*huh.Text
	text   *fieldText
	named  string
	draft  func() (string, error)
	failed error
}

type editorClosed struct {
	*inEditor
	err error
}

func hasEditor() bool { return os.Getenv("EDITOR") != "" }

func (e *editableText) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case editorClosed:
		if msg.editableText == e {
			e.text.open(msg.saved)
			e.Accessor(e.text)
			e.failed = msg.err
		}
		return e, nil
	case tea.KeyPressMsg:
		e.failed = nil
		if key.Matches(msg, key.NewBinding(key.WithKeys(editorKey))) {
			if !hasEditor() {
				return e, nil
			}
			opened := &inEditor{e, e.text.Get()}
			return e, tea.Exec(opened, func(err error) tea.Msg { return editorClosed{opened, err} })
		}
	}
	_, cmd := e.Text.Update(msg)
	return e, cmd
}

func (e *editableText) Error() error { return cmp.Or(e.failed, e.Text.Error()) }

// inEditor is what runs while the form leaves the terminal to the editor. The form may still write its own text
// before it knows of the one that was saved, so this one is apart.
type inEditor struct {
	*editableText
	saved string
}

func (i *inEditor) Run() error {
	if err := settle("sh"); err != nil {
		return err
	}
	path, err := i.draft()
	if err != nil {
		return err
	}
	opened := texts{"": core.File{Text: i.saved}}
	if err := putTexts(path, nil, opened); err != nil {
		return err
	}
	saved, err := editing{opened: opened, named: i.named, stdout: os.Stderr}.open(path, opened, nil)
	if err != nil {
		return keptText(err, path)
	}
	i.saved = strings.TrimRight(saved[""].Text, "\n")
	return removeDraft(path, saved)
}

// The editor has the terminal of xp itself.
func (*inEditor) SetStdin(io.Reader)  {}
func (*inEditor) SetStdout(io.Writer) {}
func (*inEditor) SetStderr(io.Writer) {}
