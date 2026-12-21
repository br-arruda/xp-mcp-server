package main

import (
	"errors"
	"os"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// person answers the forms at a terminal.
type person struct {
	run func(tea.Model) error
	// What goes above the form, and stays there.
	print func(...any) tea.Cmd
	// It gives the terminal to another program until that one ends.
	lend func(tea.ExecCommand, tea.ExecCallback) tea.Cmd
}

// findPerson answers nobody where a form cannot be shown or answered.
var findPerson = func() *person {
	if !canAsk() || !isTerminal(os.Stderr) {
		return nil
	}
	return &person{print: tea.Println, lend: tea.Exec, run: func(shown tea.Model) error {
		_, err := tea.NewProgram(shown, tea.WithOutput(os.Stderr)).Run()
		return err
	}}
}

var errGaveUp = errors.New("given up; nothing was created")

// step is one form of a dialogue. With no form, the dialogue is over.
type step struct {
	above string
	form  *huh.Form
	next  func() (step, error)
}

// answer asks, before the person loses what changed. One program has all the steps, because a second one could
// lose the first key to the reader that the one before it left behind.
func (p *person) answer(first step, hasChanged func() bool) error {
	shown := &page{person: p, step: first, hasChanged: hasChanged}
	err := p.run(shown)
	if shown.isOver {
		return shown.err
	}
	if err != nil && !errors.Is(err, tea.ErrInterrupted) {
		return err
	}
	return errGaveUp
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
	keys.Text.Editor = key.NewBinding(key.WithKeys(editorKey), key.WithHelp(editorKey, "your editor"))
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

// page gives to a form the keys that huh does not, asks before it is given up, and goes on to the next one.
type page struct {
	*person
	step
	hasChanged func() bool
	size       tea.WindowSizeMsg
	// The question about giving up, while it is on the screen, and its answer.
	leaving *huh.Form
	leaves  bool
	isOver  bool
	err     error
}

func (p *page) Init() tea.Cmd { return p.start(p.form) }

func (p *page) start(form *huh.Form) tea.Cmd {
	start := dressed(form).Init()
	if p.size.Width == 0 {
		return start
	}
	_, sized := form.Update(p.size)
	return tea.Batch(start, sized)
}

func (p *page) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p.isOver {
		return p, nil
	}
	switch got := msg.(type) {
	case tea.WindowSizeMsg:
		p.size = got
	case tea.PasteMsg:
		msg = tea.PasteMsg{Content: withOneLineEnd(got.Content)}
	}
	if p.leaving != nil {
		return p, p.updateLeaving(msg)
	}
	if pressed, isKey := msg.(tea.KeyPressMsg); isKey {
		switch {
		case isQuit(pressed), isEsc(pressed) && !hasUseFor(p.form, pressed):
			return p, p.leave()
		case hasNoOption(p.form) && key.Matches(pressed, key.NewBinding(key.WithKeys("up", "down", "ctrl+p", "ctrl+n", "ctrl+u"))):
			return p, nil
		}
	}
	_, cmd := p.form.Update(msg)
	if p.form.State == huh.StateCompleted {
		return p, p.goOn()
	}
	return p, cmd
}

// What comes next is found here, with the keys waiting, so that none of them goes to the form that was answered.
func (p *page) goOn() tea.Cmd {
	next, err := p.next()
	if err != nil || next.form == nil {
		return p.end(err)
	}
	p.step = next
	if next.above == "" {
		return p.start(next.form)
	}
	return tea.Batch(p.print(next.above), p.start(next.form))
}

func (p *page) end(err error) tea.Cmd {
	p.isOver, p.err = true, err
	return tea.Quit
}

func (p *page) leave() tea.Cmd {
	if !p.hasChanged() {
		return p.end(errGaveUp)
	}
	p.leaves = false
	p.leaving = huh.NewForm(huh.NewGroup(huh.NewSelect[bool]().Title("Give up? What you wrote is lost").
		Options(huh.NewOption("Go on", false), huh.NewOption("Give up", true)).Value(&p.leaves)))
	return p.start(p.leaving)
}

func (p *page) updateLeaving(msg tea.Msg) tea.Cmd {
	if pressed, isKey := msg.(tea.KeyPressMsg); isKey {
		switch {
		case isQuit(pressed):
			return p.end(errGaveUp)
		case isEsc(pressed) && !hasUseFor(p.leaving, pressed):
			p.leaving = nil
			return nil
		}
	}
	if _, isSize := msg.(tea.WindowSizeMsg); isSize {
		p.form.Update(msg)
	}
	_, cmd := p.leaving.Update(msg)
	if p.leaving.State == huh.StateNormal {
		return cmd
	}
	p.leaving = nil
	if p.leaves {
		return p.end(errGaveUp)
	}
	return nil
}

func (p *page) View() tea.View {
	switch {
	case p.isOver:
		return tea.NewView("")
	case p.leaving != nil:
		return tea.NewView(p.leaving.View())
	}
	return tea.NewView(p.form.View())
}

func isQuit(pressed tea.KeyPressMsg) bool { return key.Matches(pressed, formKeys().Quit) }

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
