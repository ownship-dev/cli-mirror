package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
)

// ── Button bar ──────────────────────────────────────────────────────────────
// Every action is a visible button.

type action struct {
	label    string
	danger   bool
	needsRow bool   // disabled when the list has no selection
	confirm  string // non-empty → confirmation modal first
	run      func(sel *tableRow) tea.Cmd
}

type buttonBar struct {
	actions []action
	cursor  int
	focused bool
}

func (b *buttonBar) move(delta int) {
	if len(b.actions) == 0 {
		return
	}
	b.cursor = (b.cursor + delta + len(b.actions)) % len(b.actions)
}

func (b *buttonBar) current() *action {
	if b.cursor < 0 || b.cursor >= len(b.actions) {
		return nil
	}
	return &b.actions[b.cursor]
}

// Wrapped breaks the bar into rows that each fit width, so a long bar never folds mid-button.
func (b *buttonBar) Wrapped(hasRow bool, width int) string {
	if len(b.actions) == 0 {
		return ""
	}
	rows := []string{}
	start, used := 0, 0
	for i := range b.actions {
		w := lipgloss.Width(b.render(i, hasRow)) + 1
		if used > 0 && used+w > width {
			rows = append(rows, b.join(start, i, hasRow))
			start, used = i, 0
		}
		used += w
	}
	rows = append(rows, b.join(start, len(b.actions), hasRow))
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (b *buttonBar) join(from, to int, hasRow bool) string {
	parts := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		p := b.render(i, hasRow)
		if i < to-1 {
			p += " "
		}
		parts = append(parts, p)
	}
	return lipgloss.JoinHorizontal(lipgloss.Center, parts...)
}

func (b *buttonBar) render(i int, hasRow bool) string {
	a := b.actions[i]
	style := stBtn
	switch {
	case b.focused && i == b.cursor && a.danger:
		style = stBtnDangerF
	case b.focused && i == b.cursor:
		style = stBtnFocus
	case a.danger:
		style = stBtnDanger
	}
	label := a.label
	if a.needsRow && !hasRow {
		label = stFaint.Render(a.label)
	}
	return style.Render(label)
}

func (b *buttonBar) View(hasRow bool) string {
	if len(b.actions) == 0 {
		return ""
	}
	parts := make([]string, len(b.actions))
	for i, a := range b.actions {
		style := stBtn
		disabled := a.needsRow && !hasRow
		switch {
		case b.focused && i == b.cursor && a.danger:
			style = stBtnDangerF
		case b.focused && i == b.cursor:
			style = stBtnFocus
		case a.danger:
			style = stBtnDanger
		}
		label := a.label
		if disabled {
			label = stFaint.Render(a.label)
		}
		parts[i] = style.Render(label)
		if i < len(b.actions)-1 {
			parts[i] += " "
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Center, parts...)
}

// ── Confirm modal ───────────────────────────────────────────────────────────

type confirmModal struct {
	message string
	bar     buttonBar
	onYes   tea.Cmd
}

func newConfirm(message string, onYes tea.Cmd) *confirmModal {
	m := &confirmModal{
		message: message,
		onYes:   onYes,
		bar: buttonBar{actions: []action{
			{label: "Cancel"},
			{label: "Confirm", danger: true},
		}},
	}
	m.bar.focused = true
	return m
}

// Update returns (stillOpen, cmd).
func (m *confirmModal) Update(msg tea.Msg) (bool, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return true, nil
	}
	switch key.String() {
	case "left", "shift+tab":
		m.bar.move(-1)
	case "right", "tab":
		m.bar.move(1)
	case "esc":
		return false, nil
	case "enter":
		if m.bar.cursor == 1 {
			return false, m.onYes
		}
		return false, nil
	}
	return true, nil
}

func (m *confirmModal) View(width int) string {
	body := stDanger.Render("⚠  ") + stTitle.Render(m.message) + "\n\n" + m.bar.View(true)
	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colDanger).
		Padding(1, 3).
		Render(body)
	return lipgloss.PlaceHorizontal(width, lipgloss.Center, panel)
}

// ── Loading spinner (hand-rolled frames driven by the auto-refresh tick) ────

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func spinnerFrame(step int) string {
	return stAccent.Render(spinnerFrames[step%len(spinnerFrames)])
}

func centered(width, height int, content string) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

func statCard(label, value, sub string) string {
	inner := stMuted.Render(label) + "\n" + stTitle.Render(value)
	if sub != "" {
		inner += "\n" + stFaint.Render(sub)
	}
	return stStatOuter.Render(inner)
}

func truncate(s string, w int) string {
	if w <= 1 || lipgloss.Width(s) <= w {
		return s
	}
	runes := []rune(s)
	if len(runes) <= w-1 {
		return s
	}
	return string(runes[:w-1]) + "…"
}

func joinLines(lines ...string) string {
	return strings.Join(lines, "\n")
}

// deref flattens a nullable wire string for display.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// guestLabel names a Proxmox guest kind; nil is the machine default, or LXC once deployed.
func guestLabel(kind, image *string) string {
	if kind == nil {
		return ""
	}
	if *kind == "vm" {
		if image != nil && *image != "" {
			return "VM · " + *image
		}
		return "VM"
	}
	return "LXC"
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func atoi(s string) (int, bool) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, s != ""
}

func parseTUINetworkFields(fields []string, body map[string]any) {
	if len(fields) < 6 {
		return
	}
	ip, cidr := strings.TrimSpace(fields[2]), ""
	if idx := strings.Index(ip, "/"); idx != -1 {
		ip, cidr = ip[:idx], ip[idx+1:]
	}
	if nc := api.BuildNetworkBody(
		strings.TrimSpace(fields[0]),                  // bridge
		strings.TrimSpace(strings.ToLower(fields[1])), // mode
		ip,
		cidr,
		strings.TrimSpace(fields[3]), // gateway
		strings.TrimSpace(fields[4]), // dns1
		strings.TrimSpace(fields[5]), // dns2
	); nc != nil {
		body["network"] = nc
	}
}

// ago turns an API timestamp into "3m ago"; anything unparseable is shown as sent.
func ago(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return orDash(ts)
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Format("2 Jan 2006")
}

// sectionTitle is a screen's small uppercase heading, with an optional faint note.
func sectionTitle(title, note string) string {
	out := stSection.Render(strings.ToUpper(title))
	if note != "" {
		out += "  " + stFaint.Render(note)
	}
	return out
}
