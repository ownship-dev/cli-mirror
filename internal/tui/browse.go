package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// browseScreen is the shared list view: live table, button bar and confirm modals.
type browseConfig struct {
	title   string
	cols    []string
	empty   string
	load    func() tea.Cmd // must resolve to dataMsg{tag: <title>} with []tableRow
	onEnter func(sel *tableRow) tea.Cmd
	actions []action
	extra   func(width int) string // optional block rendered under the table
	refresh time.Duration          // 0 = no auto-refresh
}

type browseScreen struct {
	app     *App
	cfg     browseConfig
	list    tableList
	bar     buttonBar
	modal   *confirmModal
	loaded  bool
	spin    int
	focusOn int // 0 list, 1 buttons
}

func newBrowse(app *App, cfg browseConfig) *browseScreen {
	s := &browseScreen{app: app, cfg: cfg}
	s.list = tableList{cols: cfg.cols, focused: true}
	s.bar = buttonBar{actions: cfg.actions}
	return s
}

func (s *browseScreen) Init() tea.Cmd {
	cmds := []tea.Cmd{s.cfg.load()}
	if s.cfg.refresh > 0 {
		cmds = append(cmds, tick(s.cfg.refresh))
	}
	return tea.Batch(cmds...)
}

func (s *browseScreen) Title() string { return s.cfg.title }

func (s *browseScreen) Hints() []string {
	if s.modal != nil {
		return []string{"←→ choose", "enter confirm", "esc cancel"}
	}
	hints := []string{"↑↓ select", "enter open"}
	if len(s.cfg.actions) > 0 {
		hints = append(hints, "tab actions")
	}
	return hints
}

func (s *browseScreen) syncFocus() {
	s.list.focused = s.focusOn == 0
	s.bar.focused = s.focusOn == 1
}

func (s *browseScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if s.modal != nil {
		open, cmd := s.modal.Update(msg)
		if !open {
			s.modal = nil
		}
		return s, cmd
	}

	switch msg := msg.(type) {
	case dataMsg:
		if msg.tag == s.cfg.title {
			s.loaded = true
			if rows, ok := msg.data.([]tableRow); ok {
				s.list.SetRows(rows)
			}
		}
		if msg.tag == "reload:"+s.cfg.title {
			return s, tea.Batch(s.cfg.load(), status("done"))
		}
		return s, nil
	case tickMsg:
		s.spin++
		if s.cfg.refresh == 0 {
			return s, nil
		}
		// Background refresh: no spinner, cursor kept.
		return s, tea.Batch(s.cfg.load(), tick(s.cfg.refresh))
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "shift+tab":
			if len(s.cfg.actions) > 0 {
				s.focusOn = 1 - s.focusOn
				s.syncFocus()
			}
			return s, nil
		case "left":
			if s.focusOn == 1 {
				s.bar.move(-1)
				return s, nil
			}
		case "right":
			if s.focusOn == 1 {
				s.bar.move(1)
				return s, nil
			}
		case "enter":
			if s.focusOn == 1 {
				return s, s.press()
			}
			if s.cfg.onEnter != nil {
				if sel := s.list.Selected(); sel != nil {
					return s, s.cfg.onEnter(sel)
				}
			}
			return s, nil
		}
	}
	if s.focusOn == 0 {
		s.list.Update(msg)
	}
	return s, nil
}

func (s *browseScreen) press() tea.Cmd {
	a := s.bar.current()
	if a == nil {
		return nil
	}
	sel := s.list.Selected()
	if a.needsRow && sel == nil {
		return status("nothing selected")
	}
	if a.confirm != "" {
		s.modal = newConfirm(a.confirm, a.run(sel))
		return nil
	}
	return a.run(sel)
}

func (s *browseScreen) View(width, height int) string {
	if !s.loaded {
		return centered(width, height, spinnerFrame(s.spin)+" "+stMuted.Render("loading "+s.cfg.title+"…"))
	}

	bar := ""
	barHeight := 0
	if len(s.cfg.actions) > 0 {
		bar = s.bar.Wrapped(s.list.Selected() != nil, width-2)
		barHeight = lipgloss.Height(bar) + 1
	}
	extraBlock := ""
	if s.cfg.extra != nil {
		extraBlock = s.cfg.extra(width)
	}
	extraHeight := lipgloss.Height(extraBlock)
	if extraBlock == "" {
		extraHeight = 0
	}

	tableHeight := height - barHeight - extraHeight - 4
	body := s.list.View(width-4, tableHeight, s.cfg.empty)

	count := ""
	if n := len(s.list.rows); n > 0 {
		count = fmt.Sprintf("%d", n)
	}
	parts := []string{sectionTitle(s.cfg.title, count), "", body}
	if extraBlock != "" {
		parts = append(parts, "", extraBlock)
	}
	if len(s.cfg.actions) > 0 {
		parts = append(parts, "", bar)
	}
	out := joinLines(parts...)

	if s.modal != nil {
		out += "\n\n" + s.modal.View(width-4)
	}
	return out
}
