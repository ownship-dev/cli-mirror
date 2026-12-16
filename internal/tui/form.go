package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// formScreen moves between fields with arrows and tab; enter on the last jumps to Submit.
type formField struct {
	Label       string
	Placeholder string
	Value       string
	Password    bool // mask input (secrets never render on screen)
}

type formScreen struct {
	title  string
	inputs []textinput.Model
	labels []string
	focus  int // 0..len(inputs)-1 fields, len(inputs) = buttons
	bar    buttonBar
	submit func(values []string) tea.Cmd
}

func newForm(title string, fields []formField, submit func(values []string) tea.Cmd) *formScreen {
	inputs := make([]textinput.Model, len(fields))
	labels := make([]string, len(fields))
	for i, f := range fields {
		in := textinput.New()
		in.Placeholder = f.Placeholder
		in.SetValue(f.Value)
		in.CharLimit = 200
		in.Width = 44
		in.PromptStyle = stAccent
		if f.Password {
			in.EchoMode = textinput.EchoPassword
			in.EchoCharacter = '•'
		}
		if i == 0 {
			in.Focus()
		}
		inputs[i] = in
		labels[i] = f.Label
	}
	f := &formScreen{title: title, inputs: inputs, labels: labels, submit: submit}
	f.bar = buttonBar{actions: []action{{label: "Cancel"}, {label: "Submit"}}, cursor: 1}
	return f
}

func (f *formScreen) Init() tea.Cmd { return textinput.Blink }
func (f *formScreen) Title() string { return f.title }
func (f *formScreen) Hints() []string {
	if f.focus == len(f.inputs) {
		return []string{"←→ choose", "enter press"}
	}
	return []string{"↑↓ fields", "enter next"}
}

func (f *formScreen) values() []string {
	values := make([]string, len(f.inputs))
	for i := range f.inputs {
		values[i] = strings.TrimSpace(f.inputs[i].Value())
	}
	return values
}

func (f *formScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	onButtons := f.focus == len(f.inputs)
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "enter":
			if onButtons {
				if f.bar.cursor == 1 {
					return f, f.submit(f.values())
				}
				return f, pop
			}
			f.setFocus(f.focus + 1)
			return f, nil
		case "tab", "down":
			f.setFocus(f.focus + 1)
			return f, nil
		case "shift+tab", "up":
			f.setFocus(f.focus - 1)
			return f, nil
		case "left":
			if onButtons {
				f.bar.move(-1)
				return f, nil
			}
		case "right":
			if onButtons {
				f.bar.move(1)
				return f, nil
			}
		}
	}
	if !onButtons {
		var cmd tea.Cmd
		f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
		return f, cmd
	}
	return f, nil
}

func (f *formScreen) setFocus(i int) {
	total := len(f.inputs) + 1
	i = (i + total) % total
	if f.focus < len(f.inputs) {
		f.inputs[f.focus].Blur()
	}
	f.focus = i
	f.bar.focused = f.focus == len(f.inputs)
	if f.focus < len(f.inputs) {
		f.inputs[f.focus].Focus()
	}
}

func (f *formScreen) View(width, height int) string {
	var b strings.Builder
	for i := range f.inputs {
		label := stMuted.Render(f.labels[i])
		if i == f.focus {
			label = stAccent.Render("▸ ") + stTitle.Render(f.labels[i])
		} else {
			label = "  " + label
		}
		b.WriteString(label + "\n  " + f.inputs[i].View() + "\n\n")
	}
	fields := strings.TrimRight(b.String(), "\n")
	// The button bar is multi-line, so join it as a block.
	buttons := lipgloss.NewStyle().MarginLeft(2).Render(f.bar.View(true))
	body := lipgloss.JoinVertical(lipgloss.Left, stEyebrow.Render(f.title), "", fields, "", buttons)

	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorderF).
		Padding(1, 3).
		Render(body)
	return centered(width, height, panel)
}
