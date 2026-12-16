package tui

import "github.com/charmbracelet/lipgloss"

// The dashboard's palette: near-black canvas, iris accent (--iris #5b5bff), neutral grays.
var (
	colAccent  = lipgloss.Color("#8f8fff") // iris, lifted for text on a terminal background
	colIris    = lipgloss.Color("#5b5bff") // iris itself: marks, focused borders
	colText    = lipgloss.Color("#fafafa")
	colMuted   = lipgloss.Color("#a1a1aa")
	colFaint   = lipgloss.Color("#5f5f68")
	colDanger  = lipgloss.Color("#f87171")
	colOK      = lipgloss.Color("#34d399")
	colWarn    = lipgloss.Color("#fbbf24")
	colBorder  = lipgloss.Color("#26262c")
	colBorderF = lipgloss.Color("#4b4bd6") // focused panel border
	colBgSel   = lipgloss.Color("#1b1b2e") // selected row wash
	colBgCard  = lipgloss.Color("#111114")

	stTitle   = lipgloss.NewStyle().Bold(true).Foreground(colText)
	stEyebrow = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stMuted   = lipgloss.NewStyle().Foreground(colMuted)
	stFaint   = lipgloss.NewStyle().Foreground(colFaint)
	stAccent  = lipgloss.NewStyle().Foreground(colAccent)
	stDanger  = lipgloss.NewStyle().Foreground(colDanger)
	stHeader  = lipgloss.NewStyle().Foreground(colFaint).Bold(true)
	// Section titles inside a screen, like the dashboard's small uppercase eyebrows.
	stSection = lipgloss.NewStyle().Foreground(colMuted).Bold(true)
	stGroup   = lipgloss.NewStyle().Foreground(colFaint).Bold(true).Padding(0, 1)
	stBrand   = lipgloss.NewStyle().Foreground(colText).Bold(true)
	stMark    = lipgloss.NewStyle().Foreground(colIris)

	// Panels light up their border on focus.
	stPanel      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(0, 1)
	stPanelFocus = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorderF).Padding(0, 1)

	// Sidebar items.
	stNavItem   = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 1)
	stNavActive = lipgloss.NewStyle().Foreground(colText).Background(colBgCard).Bold(true).Padding(0, 1)
	stNavFocus  = lipgloss.NewStyle().Foreground(colText).Background(colBgSel).Bold(true).Padding(0, 1)

	// Buttons are visible, selectable chips.
	stBtn        = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 2).Border(lipgloss.RoundedBorder()).BorderForeground(colBorder)
	stBtnFocus   = lipgloss.NewStyle().Foreground(colText).Bold(true).Padding(0, 2).Border(lipgloss.RoundedBorder()).BorderForeground(colAccent)
	stBtnDanger  = lipgloss.NewStyle().Foreground(colDanger).Padding(0, 2).Border(lipgloss.RoundedBorder()).BorderForeground(colBorder)
	stBtnDangerF = lipgloss.NewStyle().Foreground(colText).Bold(true).Background(lipgloss.Color("#4a1d1d")).Padding(0, 2).Border(lipgloss.RoundedBorder()).BorderForeground(colDanger)

	// Table rows.
	stRow      = lipgloss.NewStyle().Foreground(colText)
	stRowSel   = lipgloss.NewStyle().Foreground(colText).Background(colBgSel).Bold(true)
	stRowSelBl = lipgloss.NewStyle().Foreground(colMuted).Background(colBgSel)

	// Tabs.
	stTabOn  = lipgloss.NewStyle().Foreground(colText).Background(colBgCard).Bold(true).Padding(0, 1)
	stTabOff = lipgloss.NewStyle().Foreground(colMuted).Padding(0, 1)
	stTabFoc = lipgloss.NewStyle().Foreground(colText).Background(colBgSel).Bold(true).Padding(0, 1)

	stStatOuter = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(0, 2)
	stFooter    = lipgloss.NewStyle().Foreground(colFaint)
	// Footer keys read as small chips, like the dashboard's ⌘K hint.
	stFootKey = lipgloss.NewStyle().Foreground(colText).Background(colBorder).Padding(0, 1)
)

func statusColor(status string) lipgloss.Style {
	switch status {
	case "live", "online", "resolved", "succeeded", "success", "active":
		return lipgloss.NewStyle().Foreground(colOK)
	case "failed", "offline", "error", "denied":
		return lipgloss.NewStyle().Foreground(colDanger)
	case "building", "deploying", "queued", "pending", "running", "sleeping":
		return lipgloss.NewStyle().Foreground(colWarn)
	// Amber like web and iOS: "needs you", not offline's red.
	case "unpaired", "missing":
		return lipgloss.NewStyle().Foreground(colWarn)
	default:
		return stMuted
	}
}

func dot(status string) string {
	return statusColor(status).Render("●")
}
