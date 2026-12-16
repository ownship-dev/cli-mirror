package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// pushMsg/popMsg drive the navigation stack from inside screens.
type pushMsg struct{ screen Screen }
type popMsg struct{}

// popNMsg pops several screens at once, as after a form opened from a detail view.
type popNMsg int

// statusMsg flashes a line in the footer (successes, progress notes).
type statusMsg string

// errMsg surfaces an API failure without leaving the current screen.
type errMsg struct{ err error }

// dataMsg delivers a payload; screens match on its type and their `tag`.
type dataMsg struct {
	tag  string
	data any
}

// tickMsg is the auto-refresh heartbeat.
type tickMsg time.Time

// sseLineMsg is one log line pushed from a background SSE stream.
type sseLineMsg struct {
	stream int
	text   string
}

// sseDoneMsg signals the stream closed (deploy finished or connection lost).
type sseDoneMsg struct{ err error }

func push(s Screen) tea.Cmd          { return func() tea.Msg { return pushMsg{screen: s} } }
func pop() tea.Msg                   { return popMsg{} }
func status(s string) tea.Cmd        { return func() tea.Msg { return statusMsg(s) } }
func fail(err error) tea.Msg         { return errMsg{err: err} }
func data(tag string, d any) tea.Msg { return dataMsg{tag: tag, data: d} }

func tick(every time.Duration) tea.Cmd {
	return tea.Tick(every, func(t time.Time) tea.Msg { return tickMsg(t) })
}
