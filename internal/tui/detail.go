package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// detailScreen shows one item with its actions, keeping destructive ones off the lists.
type detailScreen struct {
	title  string
	render func(width int) string
	bar    buttonBar
	modal  *confirmModal
}

func newDetail(title string, render func(width int) string, actions []action) *detailScreen {
	s := &detailScreen{title: title, render: render}
	s.bar = buttonBar{actions: actions, focused: true}
	return s
}

func (s *detailScreen) Init() tea.Cmd { return nil }
func (s *detailScreen) Title() string { return s.title }
func (s *detailScreen) Hints() []string {
	if s.modal != nil {
		return []string{"←→ choose", "enter confirm"}
	}
	return []string{"←→ choose action", "enter press"}
}

func (s *detailScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if s.modal != nil {
		open, cmd := s.modal.Update(msg)
		if !open {
			s.modal = nil
		}
		return s, cmd
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "left", "shift+tab":
			s.bar.move(-1)
		case "right", "tab":
			s.bar.move(1)
		case "enter":
			if a := s.bar.current(); a != nil {
				if a.confirm != "" {
					s.modal = newConfirm(a.confirm, a.run(nil))
					return s, nil
				}
				return s, a.run(nil)
			}
		}
	}
	return s, nil
}

func (s *detailScreen) View(width, height int) string {
	out := s.render(width) + "\n\n" + s.bar.Wrapped(true, width)
	if s.modal != nil {
		out += "\n\n" + s.modal.View(width)
	}
	return out
}
