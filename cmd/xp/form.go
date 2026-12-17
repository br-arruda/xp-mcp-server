package main

import (
	"errors"
	"io"
	"os"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// person answers the forms at a terminal.
type person struct {
	out io.Writer
	run func(tea.Model) error
}

// findPerson answers nobody where a form cannot be shown or answered.
var findPerson = func() *person {
	if !canAsk() || !isTerminal(os.Stderr) {
		return nil
	}
	return &person{out: os.Stderr, run: func(shown tea.Model) error {
		_, err := tea.NewProgram(shown, tea.WithOutput(os.Stderr)).Run()
		return err
	}}
}

var errGaveUp = errors.New("given up; nothing was created")

// answer asks before the person loses what changed.
func (p *person) answer(form *huh.Form, hasChanged func() bool) error {
	dressed(form)
	form.SubmitCmd, form.CancelCmd = tea.Quit, tea.Quit
	if err := p.run(&page{form: form, hasChanged: hasChanged}); err != nil && !errors.Is(err, tea.ErrInterrupted) {
		return err
	}
	if form.State != huh.StateCompleted {
		return errGaveUp
	}
	return nil
}

func dressed(form *huh.Form) *huh.Form {
	return form.WithTheme(huh.ThemeFunc(plainTheme)).WithKeyMap(formKeys())
}

const editorKey = "ctrl+e"

func formKeys() *huh.KeyMap {
	keys := huh.NewDefaultKeyMap()
	keys.Quit = key.NewBinding(key.WithKeys("ctrl+c", "ctrl+d"))
	// In a text of several lines Enter is one more line, as in any editor.
	keys.Text.NewLine = key.NewBinding(key.WithKeys("enter", "ctrl+j"), key.WithHelp("enter", "new line"))
	keys.Text.Next = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next"))
	keys.Text.Submit = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "submit"))
	keys.Text.Editor = key.NewBinding(key.WithKeys(editorKey), key.WithHelp(editorKey, "$EDITOR"))
	return keys
}

// plainTheme has only the colors that the person gave to the terminal, so that it is read on a light one too.
func plainTheme(isDark bool) *huh.Styles {
	theme := huh.ThemeBase(isDark)
	for _, field := range []*huh.FieldStyles{&theme.Focused, &theme.Blurred} {
		field.Title = field.Title.Bold(true)
		field.Description = field.Description.Faint(true)
		field.ErrorIndicator = field.ErrorIndicator.Foreground(lipgloss.Red)
		field.ErrorMessage = lipgloss.NewStyle().Foreground(lipgloss.Red)
	}
	theme.Focused.SelectSelector = theme.Focused.SelectSelector.Foreground(lipgloss.Cyan)
	theme.Focused.MultiSelectSelector = theme.Focused.MultiSelectSelector.Foreground(lipgloss.Cyan)
	theme.Group.Title = theme.Focused.Title.Underline(true)
	return theme
}

// page gives to a form the keys that huh does not, and asks before it is given up.
type page struct {
	form       *huh.Form
	hasChanged func() bool
	size       tea.WindowSizeMsg
	// The question about giving up, while it is on the screen, and its answer.
	leaving *huh.Form
	leaves  bool
}

var giveUpKey = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

func (p *page) Init() tea.Cmd { return p.form.Init() }

func (p *page) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, isSize := msg.(tea.WindowSizeMsg); isSize {
		p.size = size
	}
	if p.leaving != nil {
		return p, p.updateLeaving(msg)
	}
	if pressed, isKey := msg.(tea.KeyPressMsg); isKey {
		switch {
		case key.Matches(pressed, formKeys().Quit), isEsc(pressed) && !hasUseFor(p.form, pressed):
			if p.hasChanged() {
				return p, p.askToLeave()
			}
			msg = giveUpKey
		case hasNoOption(p.form) && key.Matches(pressed, key.NewBinding(key.WithKeys("up", "down", "ctrl+p", "ctrl+n", "ctrl+u"))):
			return p, nil
		}
	}
	_, cmd := p.form.Update(msg)
	return p, cmd
}

func (p *page) askToLeave() tea.Cmd {
	p.leaves = false
	p.leaving = dressed(huh.NewForm(huh.NewGroup(huh.NewSelect[bool]().Title("Give up? What you wrote is lost").
		Options(huh.NewOption("Go on", false), huh.NewOption("Give up", true)).Value(&p.leaves))))
	start := p.leaving.Init()
	_, sized := p.leaving.Update(p.size)
	return tea.Batch(start, sized)
}

func (p *page) updateLeaving(msg tea.Msg) tea.Cmd {
	if pressed, isKey := msg.(tea.KeyPressMsg); isKey && isEsc(pressed) && !hasUseFor(p.leaving, pressed) {
		p.leaving = nil
		return nil
	}
	if _, isSize := msg.(tea.WindowSizeMsg); isSize {
		p.form.Update(msg)
	}
	_, cmd := p.leaving.Update(msg)
	switch {
	case p.leaving.State == huh.StateNormal:
		return cmd
	case p.leaving.State == huh.StateAborted || p.leaves:
		_, cmd = p.form.Update(giveUpKey)
		return cmd
	}
	p.leaving = nil
	return nil
}

func (p *page) View() tea.View {
	if p.leaving != nil && p.form.State == huh.StateNormal {
		return tea.NewView(p.leaving.View())
	}
	return tea.NewView(p.form.View())
}

func isEsc(pressed tea.KeyPressMsg) bool {
	return key.Matches(pressed, key.NewBinding(key.WithKeys("esc")))
}

func hasUseFor(form *huh.Form, pressed tea.KeyPressMsg) bool {
	return slices.ContainsFunc(form.KeyBinds(), func(one key.Binding) bool { return key.Matches(pressed, one) })
}

// Where a filter left no option, huh would go to one before the first, and fail when it is chosen.
func hasNoOption(form *huh.Form) bool {
	list, isList := form.GetFocusedField().(interface{ Hovered() (string, bool) })
	if !isList {
		return false
	}
	_, isThere := list.Hovered()
	return !isThere
}
