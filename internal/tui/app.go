// Package tui is the full-screen dashboard: sidebar, live panels and visible
// buttons — drivable with arrows/tab/enter alone, no memorized shortcuts.
package tui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
)

// Screen is one stacked view inside the content pane.
type Screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (Screen, tea.Cmd)
	View(width, height int) string
	Title() string
	Hints() []string
}

// closer lets streaming screens cancel their goroutines when popped.
type closer interface{ Close() }

type navSection struct {
	label string
	icon  string
	group string                 // heading drawn above the first item of each group
	make  func(app *App) Screen  // nil for action items (logout/quit)
	run   func(app *App) tea.Cmd // action items only
}

const (
	focusSidebar = iota
	focusContent
)

// Grouped like the dashboard's sidebar; the order is the arrow order.
func defaultSections() []navSection {
	return []navSection{
		{label: "Dashboard", icon: "◆", make: func(a *App) Screen { return newDashboard(a) }},
		{group: "Deploy", label: "Projects", icon: "▲", make: func(a *App) Screen { return newProjects(a) }},
		{group: "Deploy", label: "Deployments", icon: "↻", make: func(a *App) Screen { return newDeployments(a) }},
		{group: "Deploy", label: "Templates", icon: "✦", make: func(a *App) Screen { return newTemplates(a) }},
		{group: "Infrastructure", label: "Machines", icon: "■", make: func(a *App) Screen { return newMachines(a) }},
		{group: "Infrastructure", label: "Databases", icon: "≣", make: func(a *App) Screen { return newDatabases(a) }},
		{group: "Configure", label: "Shared Variables", icon: "$", make: func(a *App) Screen { return newSharedVariablesSection(a) }},
		{group: "Configure", label: "Keychain", icon: "⚷", make: func(a *App) Screen { return newKeychainSection(a) }},
		{group: "Configure", label: "Channels", icon: "↗", make: func(a *App) Screen { return newChannelsSection(a) }},
		{group: "Organization", label: "Notifications", icon: "●", make: func(a *App) Screen { return newNotifications(a) }},
		{group: "Organization", label: "Search", icon: "⌕", make: func(a *App) Screen { return newSearch(a) }},
		{group: "Organization", label: "Support", icon: "?", make: func(a *App) Screen { return newSupport(a) }},
		{group: "Organization", label: "Backup buddy", icon: "⇄", make: func(a *App) Screen { return newBuddy(a) }},
		{group: "Organization", label: "Audit", icon: "≡", make: func(a *App) Screen { return newAudit(a) }},
		{group: "Organization", label: "Plan", icon: "★", make: func(a *App) Screen { return newPlanSection(a) }},
		{group: "Organization", label: "Account", icon: "○", make: func(a *App) Screen { return newAccountSection(a) }},
		{group: "Platform", label: "Status", icon: "◈", make: func(a *App) Screen { return newPlatformStatus(a) }},
		{label: "Logout", icon: "⏻", run: func(a *App) tea.Cmd {
			if err := config.RemoveCredentials(); err != nil {
				return func() tea.Msg { return fail(err) }
			}
			a.loggedOut = true
			return tea.Quit
		}},
		{label: "Quit", icon: "×", run: func(a *App) tea.Cmd { return tea.Quit }},
	}
}

type App struct {
	client  *api.Client
	creds   *config.Credentials
	program *tea.Program // set after tea.NewProgram; screens use it for SSE sends

	sections   []navSection
	section    int
	navCursor  int
	stack      []Screen // content stack for the active section
	focus      int
	width      int
	height     int
	errLine    string
	statusLine string
	loggedOut  bool

	unread    int       // the bell's count, kept live by the feed stream
	lastInput time.Time // for the presence beat's idle time
	role      string    // platform staff role; "" hides the admin panel
	// Set on the copy that drives a machine through /admin, where org-scoped commands don't reach.
	staffScope bool

	version   string
	latest    string // a newer release, once the startup check finds one
	updating  bool
	updatedTo string
}

// Run starts the TUI (bare `ownship`).
func Run(version string) error {
	creds, err := config.LoadCredentials()
	if err != nil {
		return fmt.Errorf("not logged in — run `ownship login` first (%w)", err)
	}
	client := api.New(creds.API, creds.Token)

	// Verify credentials first: /projects returns 401 for a bad token, /health doesn't.
	if err := client.Get("/projects", nil); err != nil {
		return formatAuthError(err)
	}

	app := &App{client: client, creds: creds, focus: focusContent, version: version, lastInput: time.Now()}
	app.role = platformRole(app.sessionClient())
	app.sections = defaultSections()
	if app.role != "" {
		app.sections = withAdminSection(app.sections)
	}
	app.stack = []Screen{app.sections[0].make(app)}

	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	app.program = p
	_, err = p.Run()
	if err == nil && app.updatedTo != "" {
		fmt.Printf("Updated ownship %s → %s. Run `ownship` again to use it.\n", version, app.updatedTo)
	}
	if err == nil && app.loggedOut {
		fmt.Println("Logged out — local credentials removed.")
		fmt.Println("The token stays valid until you revoke it in the dashboard (Settings → API tokens).")
		fmt.Println("Run `ownship login` to sign in again.")
	}
	return err
}

func formatAuthError(err error) error {
	// Branch on the HTTP status when the request reached the server.
	var apiErr *api.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("authentication failed — please run `ownship login` to sign in again")
		case apiErr.StatusCode >= 500:
			return fmt.Errorf("internal server error — please try again later (%w)", err)
		}
		return err
	}
	// Transport errors never carry a status — fall back to the connection hint.
	msg := err.Error()
	if strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") {
		return fmt.Errorf("could not connect to the server — please check your internet connection or the server URL")
	}
	return err
}

// sessionClient returns nil for --token logins, so callers can explain.
func (a *App) sessionClient() *api.Client {
	if a.creds == nil || a.creds.Session == "" {
		return nil
	}
	return api.New(a.creds.API, a.creds.Session)
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(a.top().Init(), checkUpdate(a.version), a.liveInit())
}

func (a *App) top() Screen { return a.stack[len(a.stack)-1] }

// openSection swaps the content pane; the caller decides focus.
func (a *App) openSection(i int) tea.Cmd {
	for _, s := range a.stack {
		if c, ok := s.(closer); ok {
			c.Close()
		}
	}
	a.section = i
	a.stack = []Screen{a.sections[i].make(a)}
	a.errLine, a.statusLine = "", ""
	return a.top().Init()
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		a.lastInput = time.Now()
	}
	if cmd, ok := a.handleLive(msg); ok {
		return a, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case pushMsg:
		a.errLine, a.statusLine = "", ""
		a.stack = append(a.stack, msg.screen)
		a.focus = focusContent
		return a, msg.screen.Init()
	case popMsg, popNMsg:
		n := 1
		if k, ok := msg.(popNMsg); ok {
			n = int(k)
		}
		for ; n > 0 && len(a.stack) > 1; n-- {
			if c, ok := a.top().(closer); ok {
				c.Close()
			}
			a.stack = a.stack[:len(a.stack)-1]
		}
		a.errLine, a.statusLine = "", ""
		// Re-init so the screen below refreshes.
		return a, a.top().Init()
	case updateAvailableMsg:
		a.offerUpdate(msg.latest)
		return a, nil
	case updateDoneMsg:
		a.updating = false
		if msg.err != nil {
			a.errLine = "update failed: " + msg.err.Error()
			return a, nil
		}
		a.updatedTo = msg.version
		return a, tea.Quit
	case errMsg:
		a.errLine = msg.err.Error()
		return a, nil
	case statusMsg:
		a.statusLine = string(msg)
		a.errLine = ""
		return a, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return a, tea.Quit
		case "esc":
			if a.focus == focusSidebar {
				a.focus = focusContent
				return a, nil
			}
			if len(a.stack) > 1 {
				return a, pop
			}
			// esc at the content root focuses the sidebar.
			a.focus = focusSidebar
			a.navCursor = a.section
			return a, nil
		}
		if a.focus == focusSidebar {
			switch msg.String() {
			case "up":
				if a.navCursor > 0 {
					a.navCursor--
				}
				return a, nil
			case "down":
				if a.navCursor < len(a.sections)-1 {
					a.navCursor++
				}
				return a, nil
			case "enter":
				if item := a.sections[a.navCursor]; item.run != nil {
					return a, item.run(a)
				}
				// Selecting a section keeps focus on the sidebar; → dives in.
				if a.navCursor != a.section {
					return a, a.openSection(a.navCursor)
				}
				return a, nil
			case "right", "tab":
				if item := a.sections[a.navCursor]; item.run != nil {
					return a, nil // action items only respond to enter
				}
				var cmd tea.Cmd
				if a.navCursor != a.section {
					cmd = a.openSection(a.navCursor)
				}
				a.focus = focusContent
				return a, cmd
			}
			return a, nil
		}
		// Left at the content root returns to the sidebar, unless a browse screen's left pane has
		// focus.
		if msg.String() == "left" && len(a.stack) == 1 {
			if bs, ok := a.top().(*browseScreen); !ok || bs.focusOn == 0 {
				a.focus = focusSidebar
				a.navCursor = a.section
				return a, nil
			}
		}
	}

	top := a.top()
	next, cmd := top.Update(msg)
	a.stack[len(a.stack)-1] = next
	return a, cmd
}

const sidebarWidth = 22

func (a *App) View() string {
	if a.width == 0 {
		return "loading…"
	}

	header := a.viewHeader()
	footer := a.viewFooter()
	contentHeight := a.height - lipgloss.Height(header) - lipgloss.Height(footer) - 2

	sidebar := a.viewSidebar(contentHeight)
	content := a.viewContent(a.width-sidebarWidth-4, contentHeight)

	main := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, content)
	return lipgloss.JoinVertical(lipgloss.Left, header, main, footer)
}

func (a *App) viewHeader() string {
	crumb := make([]string, 0, len(a.stack))
	for i, s := range a.stack {
		if i == len(a.stack)-1 {
			crumb = append(crumb, stTitle.Render(s.Title()))
		} else {
			crumb = append(crumb, stMuted.Render(s.Title()))
		}
	}
	left := " " + stMark.Render("■") + " " + stBrand.Render("ownship") + "   " + strings.Join(crumb, stFaint.Render(" / "))
	right := stFaint.Render(strings.TrimPrefix(strings.TrimPrefix(a.creds.API, "https://"), "http://")) + " "
	if a.latest != "" {
		right = stAccent.Render("↑ "+a.latest+" available") + stFaint.Render("  ·  ") + right
	}
	gap := a.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	bar := left + strings.Repeat(" ", gap) + right
	rule := stFaint.Render(strings.Repeat("─", max(0, a.width)))
	return bar + "\n" + rule
}

func (a *App) viewSidebar(height int) string {
	var b strings.Builder
	group := ""
	for i, s := range a.sections {
		if s.run != nil && i > 0 && a.sections[i-1].run == nil {
			b.WriteString("\n" + stFaint.Render(" "+strings.Repeat("─", sidebarWidth-2)) + "\n")
		}
		if s.group != "" && s.group != group {
			b.WriteString("\n" + stGroup.Render(strings.ToUpper(s.group)) + "\n")
		}
		group = s.group
		label := s.icon + "  " + s.label
		if s.label == "Notifications" && a.unread > 0 {
			label += " " + stAccent.Render(fmt.Sprintf("%d", a.unread))
		}
		switch {
		case a.focus == focusSidebar && i == a.navCursor:
			b.WriteString(stNavFocus.Width(sidebarWidth).Render(label) + "\n")
		case s.run == nil && i == a.section:
			b.WriteString(stMark.Render("▌") + stNavActive.Width(sidebarWidth-1).Render(label) + "\n")
		default:
			b.WriteString(stNavItem.Width(sidebarWidth).Render(label) + "\n")
		}
	}
	body := strings.TrimRight(b.String(), "\n")
	return lipgloss.NewStyle().Width(sidebarWidth + 2).Height(height).Render(body)
}

func (a *App) viewContent(width, height int) string {
	panel := stPanel
	if a.focus == focusContent {
		panel = stPanelFocus
	}
	inner := a.top().View(width-2, height-2)
	return panel.Width(width).Height(height).Render(inner)
}

func (a *App) viewFooter() string {
	var notice string
	switch {
	case a.errLine != "":
		notice = stDanger.Render(" ✗ " + truncate(a.errLine, a.width-4))
	case a.statusLine != "":
		notice = stAccent.Render(" ✓ " + truncate(a.statusLine, a.width-4))
	}

	var hints []string
	if a.focus == focusSidebar {
		hints = []string{"↑↓ section", "enter open"}
	} else {
		hints = a.top().Hints()
		if len(a.stack) == 1 {
			hints = append(hints, "← sidebar")
		}
		hints = append(hints, "esc back")
	}
	parts := make([]string, len(hints))
	for i, h := range hints {
		key, rest, _ := strings.Cut(h, " ")
		parts[i] = stFootKey.Render(key) + " " + stFooter.Render(rest)
	}
	line := " " + strings.Join(parts, "  ")
	if notice != "" {
		return notice + "\n" + line
	}
	return line
}
