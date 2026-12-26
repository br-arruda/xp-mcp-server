package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/unicode/norm"
)

// searchField chooses some of many options. The one of huh needs a key before the search, chooses nothing during it, and
// offers nothing new.
type searchField struct {
	*huh.Input
	options []huh.Option[string]
	chosen  *[]string
	// It answers what to call the option that a text makes besides those found, or nothing when it makes none.
	offer func(string) string
	// It answers the values of that option.
	making func(string) ([]string, error)
	// What is typed in full comes before the others found, and not in its place among them.
	fullFirst bool
	typed     string
	// The option that Enter chooses, by its place among those found, or -1, where Enter goes on.
	at      int
	refused error
	focused bool
	width   int
	// The lines below the search, always the same number, because huh counts them only once.
	lines int
}

func newSearchField(title, description string, options []huh.Option[string], chosen *[]string) *searchField {
	const least, most = 2, 5
	s := &searchField{options: options, chosen: chosen, at: -1, lines: 2 + min(max(len(options), least), most)}
	s.Input = huh.NewInput().Title(title).Description(description).Value(&s.typed)
	return s
}

func (s *searchField) isSearching() bool { return strings.TrimSpace(s.typed) != "" }

// inFull answers the value that an option has when what was typed is the whole of it.
func (s *searchField) inFull() string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s.typed)), "#")
}

func (s *searchField) found() []huh.Option[string] {
	typed := strings.TrimSpace(s.typed)
	words := strings.Fields(plain(typed))
	for n := range words {
		words[n] = strings.TrimPrefix(words[n], "#")
	}
	inFull := s.inFull()
	var found []huh.Option[string]
	isThere := false
	for _, option := range s.options {
		shown := plain(option.Key)
		switch {
		case option.Value == inFull && s.fullFirst:
			isThere = true
			found = slices.Insert(found, 0, option)
		case !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(shown, word) }):
			isThere = isThere || option.Value == inFull
			found = append(found, option)
		}
	}
	if typed != "" && !isThere {
		if offered := s.offer(typed); offered != "" {
			found = append(found, huh.NewOption(offered, ""))
		}
	}
	return found
}

// plain answers a text with no capitals and no accents, which are often left out in a search.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
}

func (s *searchField) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	pressed, isKey := msg.(tea.KeyPressMsg)
	if isKey {
		s.refused = nil
		switch name := pressed.String(); {
		case name == "esc":
			s.search("")
			return s, nil
		case name == "up":
			top := -1
			if s.isSearching() {
				top = min(s.at, 0)
			}
			s.at = max(s.at-1, top)
			return s, nil
		case name == "down":
			s.at = min(s.at+1, len(s.found())-1)
			return s, nil
		case name == "space" && !s.isSearching() && s.at >= 0:
			s.toggle(s.found()[s.at].Value)
			return s, nil
		case name == "enter" && s.at >= 0, (name == "enter" || name == "tab") && s.isSearching():
			s.choose()
			return s, nil
		}
	}
	before := s.typed
	_, cmd := s.Input.Update(msg)
	if s.typed != before {
		s.at = s.first()
	}
	return s, cmd
}

// first is where the search starts: at an option only when something was typed, and there is one. It is the one typed
// in full, wherever it is, so that Enter does not choose another that only has it inside.
func (s *searchField) first() int {
	found := s.found()
	if !s.isSearching() || len(found) == 0 {
		return -1
	}
	inFull := s.inFull()
	return max(slices.IndexFunc(found, func(one huh.Option[string]) bool { return inFull != "" && one.Value == inFull }), 0)
}

func (s *searchField) search(text string) {
	s.typed = text
	s.Value(&s.typed)
	s.at = s.first()
}

func (s *searchField) choose() {
	if s.at < 0 {
		s.refused = fmt.Errorf("no open item matches %q", strings.TrimSpace(s.typed))
		return
	}
	if value := s.found()[s.at].Value; value != "" {
		s.toggle(value)
	} else if s.refused = s.add(); s.refused != nil {
		return
	}
	s.search("")
}

func (s *searchField) add() error {
	made, err := s.making(s.typed)
	if err != nil {
		return err
	}
	for _, value := range made {
		if !slices.Contains(*s.chosen, value) {
			*s.chosen = append(*s.chosen, value)
		}
	}
	s.options = withChosen(s.options, *s.chosen)
	return nil
}

func (s *searchField) toggle(value string) {
	// A list that shares its values with this one, such as what was asked for at first, stays as it is.
	now := slices.DeleteFunc(slices.Clone(*s.chosen), func(one string) bool { return one == value })
	if len(now) == len(*s.chosen) {
		now = append(now, value)
	}
	if len(now) == 0 {
		now = nil
	}
	*s.chosen = now
}

// withChosen puts what is chosen and is not among the options before them, so that it is seen.
func withChosen(options []huh.Option[string], chosen []string) []huh.Option[string] {
	var others []huh.Option[string]
	for _, value := range chosen {
		if !slices.ContainsFunc(options, func(one huh.Option[string]) bool { return one.Value == value }) {
			others = append(others, huh.NewOption(value, value))
		}
	}
	return slices.Concat(others, options)
}

func (s *searchField) Error() error { return cmp.Or(s.refused, s.Input.Error()) }

func (s *searchField) Focus() tea.Cmd {
	s.focused = true
	return s.Input.Focus()
}

func (s *searchField) Blur() tea.Cmd {
	s.focused = false
	return s.Input.Blur()
}

func (s *searchField) KeyBinds() []key.Binding {
	help := func(keys, shown, does string) key.Binding {
		return key.NewBinding(key.WithKeys(keys), key.WithHelp(shown, does))
	}
	binds := []key.Binding{help("down", "↑/↓", "move")}
	if s.at >= 0 {
		binds = append(binds, help("enter", "enter", "choose"))
	}
	switch {
	case s.isSearching():
		return append(binds, help("esc", "esc", "clear"))
	case s.at >= 0:
		return append(binds, help("tab", "tab", "next"))
	}
	return append(binds, s.Input.KeyBinds()...)
}

func (s *searchField) WithWidth(width int) huh.Field {
	s.width = width
	s.Input.WithWidth(width)
	return s
}

func (s *searchField) WithHeight(height int) huh.Field {
	s.lines = max(height-lipgloss.Height(s.Input.View()), 2)
	return s
}

func (s *searchField) View() string {
	styles := plainTheme(false).Blurred
	if s.focused {
		styles = plainTheme(false).Focused
	}
	width := max(s.width-styles.Base.GetHorizontalFrameSize(), 1)
	lines := s.linesOfChosen(width)
	found := s.found()
	room := s.lines - len(lines)
	for n := max(s.at-room+1, 0); n < len(found) && len(lines) < s.lines; n++ {
		lines = append(lines, ansi.Truncate(s.line(styles, found[n], n == s.at), width, "…"))
	}
	for len(lines) < s.lines {
		lines = append(lines, "")
	}
	return s.Input.View() + "\n" + styles.Base.Width(s.width).Render(strings.Join(lines, "\n"))
}

// linesOfChosen leaves out the ones chosen first when they do not fit, because an option has to be seen below them.
func (s *searchField) linesOfChosen(width int) []string {
	if len(*s.chosen) == 0 {
		return nil
	}
	room := max(s.lines-2, 1)
	for out := 0; ; out++ {
		shown := slices.Clone((*s.chosen)[out:])
		if out > 0 {
			shown = slices.Insert(shown, 0, fmt.Sprintf("%d more", out))
		}
		lines := strings.Split(ansi.Wrap("Chosen: "+strings.Join(shown, ", "), width, ""), "\n")
		if len(lines) <= room || out == len(*s.chosen)-1 {
			return lines[:min(len(lines), room)]
		}
	}
}

func (s *searchField) line(styles huh.FieldStyles, option huh.Option[string], isAt bool) string {
	selector := styles.MultiSelectSelector.String()
	if !isAt {
		selector = strings.Repeat(" ", lipgloss.Width(selector))
	}
	mark := styles.UnselectedPrefix
	if slices.Contains(*s.chosen, option.Value) {
		mark = styles.SelectedPrefix
	}
	return selector + mark.String() + option.Key
}
