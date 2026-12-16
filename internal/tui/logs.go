package tui

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/ownship/cli/internal/logtone"
)

// logView follows the tail until the user scrolls up; reaching the bottom resumes.
type logView struct {
	app    *App
	title  string
	path   string
	vp     viewport.Model
	lines  []string
	follow bool
	done   bool
	spin   int
	cancel context.CancelFunc
	sized  bool
}

func newLogView(app *App, deploymentID, title string) *logView {
	return &logView{app: app, title: title, path: "/deployments/" + deploymentID + "/logs/stream", follow: true}
}

func newRuntimeLogView(app *App, projectID, title string) *logView {
	return &logView{app: app, title: title, path: "/projects/" + projectID + "/runtime-logs/stream", follow: true}
}

func (s *logView) Init() tea.Cmd {
	if s.cancel != nil {
		return nil // already streaming; Init re-runs when a screen above pops
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go stream(s.app.client, s.app.program, ctx, s.path)
	return tick(streamSpinnerTick)
}

const streamSpinnerTick = 160e6 // 160ms — keeps the "live" pulse smooth

func (s *logView) Close() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *logView) Title() string { return s.title }

func (s *logView) Hints() []string {
	if s.done {
		return []string{"↑↓ scroll", "stream ended"}
	}
	return []string{"↑↓ scroll", "end jump to tail"}
}

func (s *logView) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.vp.Width = msg.Width
		s.vp.Height = msg.Height - 6
		s.sized = true
		s.vp.SetContent(strings.Join(s.lines, "\n"))
		return s, nil
	case tickMsg:
		s.spin++
		if s.done {
			return s, nil
		}
		return s, tick(streamSpinnerTick)
	case sseLineMsg:
		text := logtone.Render(msg.text, msg.stream)
		s.lines = append(s.lines, text)
		s.vp.SetContent(strings.Join(s.lines, "\n"))
		if s.follow {
			s.vp.GotoBottom()
		}
		return s, nil
	case sseDoneMsg:
		s.done = true
		return s, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "pgup":
			s.follow = false
		case "end":
			s.follow = true
			s.vp.GotoBottom()
		case "down", "pgdown":
			if s.vp.AtBottom() {
				s.follow = true
			}
		}
	case tea.MouseMsg:
		if msg.Button == tea.MouseButtonWheelUp {
			s.follow = false
		}
		if msg.Button == tea.MouseButtonWheelDown && s.vp.AtBottom() {
			s.follow = true
		}
	}
	var cmd tea.Cmd
	s.vp, cmd = s.vp.Update(msg)
	return s, cmd
}

func (s *logView) View(width, height int) string {
	if !s.sized {
		s.vp.Width = width
		s.vp.Height = height - 2
		s.sized = true
		s.vp.SetContent(strings.Join(s.lines, "\n"))
		if s.follow {
			s.vp.GotoBottom()
		}
	}

	var banner string
	switch {
	case s.done:
		banner = stFaint.Render("── stream ended ──")
	case s.follow:
		banner = spinnerFrame(s.spin) + " " + stMuted.Render("live — following the tail")
	default:
		banner = stAccent.Render("⏸ paused") + " " + stFaint.Render("— press end to follow again")
	}

	if len(s.lines) == 0 && !s.done {
		return centered(width, height, spinnerFrame(s.spin)+" "+stMuted.Render("waiting for logs…"))
	}
	return banner + "\n" + s.vp.View()
}
