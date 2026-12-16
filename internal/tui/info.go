package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// infoScreen is read-only: a muted intro line, then accented commands to copy.
type infoScreen struct {
	title string
	lines []string
}

func newInfoScreen(title string, lines ...string) Screen {
	return &infoScreen{title: title, lines: lines}
}

func (s *infoScreen) Init() tea.Cmd                    { return nil }
func (s *infoScreen) Title() string                    { return s.title }
func (s *infoScreen) Hints() []string                  { return []string{"esc back"} }
func (s *infoScreen) Update(tea.Msg) (Screen, tea.Cmd) { return s, nil }

func (s *infoScreen) View(width, height int) string {
	rendered := make([]string, 0, len(s.lines)+1)
	for i, l := range s.lines {
		if i == 0 {
			rendered = append(rendered, stMuted.Render(l), "")
		} else {
			rendered = append(rendered, stAccent.Render(l))
		}
	}
	body := joinLines(rendered...)
	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorderF).
		Padding(1, 3).
		Render(body)
	return centered(width, height, panel)
}
