package tui

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/jsonview"
)

// docScreen is a scrollable text view with a button bar, for details too long or too varied
// for a table (admin records, hardware reports, a template's update).
type docScreen struct {
	title   string
	tag     string
	load    func() (string, error)
	vp      viewport.Model
	bar     buttonBar
	modal   *confirmModal
	text    string
	loaded  bool
	sized   bool
	actions []action
}

func newDocScreen(title string, load func() (string, error), actions []action) *docScreen {
	s := &docScreen{title: title, tag: "doc:" + title, load: load, actions: actions}
	s.bar = buttonBar{actions: actions, focused: true}
	return s
}

// newJSONScreen renders a GET response generically.
func newJSONScreen(client *api.Client, title, path string, actions []action) *docScreen {
	return newDocScreen(title, func() (string, error) { return getRendered(client, path) }, actions)
}

func getRendered(client *api.Client, path string) (string, error) {
	var raw json.RawMessage
	if err := client.Get(path, &raw); err != nil {
		return "", err
	}
	v, err := jsonview.Decode(raw)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(jsonview.Render(v, ""), "\n"), nil
}

func (s *docScreen) Init() tea.Cmd {
	load, tag := s.load, s.tag
	return func() tea.Msg {
		text, err := load()
		if err != nil {
			return fail(err)
		}
		return data(tag, text)
	}
}

func (s *docScreen) Title() string { return s.title }

func (s *docScreen) Hints() []string {
	if s.modal != nil {
		return []string{"←→ choose", "enter confirm"}
	}
	if len(s.actions) == 0 {
		return []string{"↑↓ scroll"}
	}
	return []string{"↑↓ scroll", "←→ choose action", "enter press"}
}

func (s *docScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if s.modal != nil {
		open, cmd := s.modal.Update(msg)
		if !open {
			s.modal = nil
		}
		return s, cmd
	}
	switch msg := msg.(type) {
	case dataMsg:
		if msg.tag == s.tag {
			s.text, _ = msg.data.(string)
			s.loaded = true
			s.vp.SetContent(s.text)
		}
		if msg.tag == "reload:"+s.tag {
			return s, s.Init()
		}
		return s, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "left", "shift+tab":
			s.bar.move(-1)
			return s, nil
		case "right", "tab":
			s.bar.move(1)
			return s, nil
		case "enter":
			if a := s.bar.current(); a != nil {
				if a.confirm != "" {
					s.modal = newConfirm(a.confirm, a.run(nil))
					return s, nil
				}
				return s, a.run(nil)
			}
			return s, nil
		}
	}
	var cmd tea.Cmd
	s.vp, cmd = s.vp.Update(msg)
	return s, cmd
}

func (s *docScreen) View(width, height int) string {
	if !s.loaded {
		return centered(width, height, stMuted.Render("loading…"))
	}
	barH := 0
	if len(s.actions) > 0 {
		barH = lipgloss.Height(s.bar.Wrapped(true, width)) + 2
	}
	if !s.sized || s.vp.Width != width || s.vp.Height != height-barH {
		s.vp.Width, s.vp.Height = width, max(3, height-barH)
		s.vp.SetContent(s.text)
		s.sized = true
	}
	out := s.vp.View()
	if len(s.actions) > 0 {
		out += "\n\n" + s.bar.Wrapped(true, width)
	}
	if s.modal != nil {
		out += "\n\n" + s.modal.View(width)
	}
	return out
}

// reloadDoc refreshes the docScreen titled title after an action.
func reloadDoc(title string) tea.Msg { return data("reload:doc:"+title, nil) }

// RunCommand runs an `ownship` command and returns its output; the cli package sets it, so
// the TUI reuses each command's logic instead of a second copy.
var RunCommand func(projectID string, args []string) (string, error)

// newCommandScreen shows a command's output, re-run on reload, with actions beside it.
func newCommandScreen(title, projectID string, args []string, actions []action) *docScreen {
	return newDocScreen(title, func() (string, error) { return runCommand(projectID, args...) }, actions)
}

func runCommand(projectID string, args ...string) (string, error) {
	if RunCommand == nil {
		return "", errors.New("commands are not wired into the TUI")
	}
	text, err := RunCommand(projectID, args)
	return strings.TrimRight(text, "\n"), err
}

// commandAction runs a command as a button, then reloads the screen titled reload ("" for
// none) and shows the command's last line.
func commandAction(label, confirm, reload, projectID string, args ...string) action {
	return action{label: label, confirm: confirm, danger: confirm != "", run: func(*tableRow) tea.Cmd {
		return runThen(projectID, args, func() tea.Msg {
			if reload == "" {
				return nil
			}
			return reloadDoc(reload)
		})
	}}
}

// runThen runs a command, then delivers next followed by the command's last line.
func runThen(projectID string, args []string, next func() tea.Msg) tea.Cmd {
	return func() tea.Msg {
		text, err := runCommand(projectID, args...)
		if err != nil {
			return fail(err)
		}
		lines := strings.Split(strings.TrimSpace(text), "\n")
		last := statusMsg(strings.TrimSpace(lines[len(lines)-1]))
		return tea.Sequence(next, func() tea.Msg { return last })()
	}
}

// commandForm asks for values, runs the command build makes of them and returns to the screen
// below, which reloads.
func commandForm(title, projectID string, fields []formField, build func(v []string) ([]string, error)) tea.Cmd {
	return push(newForm(title, fields, func(v []string) tea.Cmd {
		args, err := build(v)
		if err != nil {
			return func() tea.Msg { return fail(err) }
		}
		return runThen(projectID, args, pop)
	}))
}
