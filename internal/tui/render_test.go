package tui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
	"github.com/ownship/cli/internal/config"
)

// newTestApp builds an App with fake data — no network, deterministic frames.
func newTestApp() *App {
	app := &App{creds: &config.Credentials{API: "https://api.ownship.dev"}, focus: focusContent}
	app.sections = defaultSections()
	return app
}

func seedDashboard(app *App) *dashboard {
	d := newDashboard(app)
	app.stack = []Screen{d}
	d.Update(dataMsg{tag: "dash:projects", data: &[]api.Project{
		{ID: "p1", Name: "my-api", Status: "live", MemoryMB: 512, Vcpu: 1, RepoFullName: "antonio/my-api", Ingress: "cloudflare"},
		{ID: "p2", Name: "umami", Status: "building", MemoryMB: 1024, Vcpu: 2, RepoFullName: "antonio/umami"},
	}})
	d.Update(dataMsg{tag: "dash:machines", data: &[]api.Machine{
		{ID: "h1", Name: "proxmox-01", Status: "online", IsProxmox: true, WorkloadCount: 3},
		{ID: "h2", Name: "nuc", Status: "offline"},
	}})
	d.Update(dataMsg{tag: "dash:deployments", data: &[]api.Deployment{
		{ID: "d1", Number: 12, Status: "building", Trigger: "manual", CommitSha: "abc1234def", CreatedAt: "2026-07-13"},
		{ID: "d2", Number: 11, Status: "success", Trigger: "push", CommitSha: "778899aabb", CreatedAt: "2026-07-12"},
		{ID: "d3", Number: 10, Status: "failed", Trigger: "push", CommitSha: "5544332211", CreatedAt: "2026-07-12"},
	}})
	return d
}

// TestFrameSnapshot renders full frames to a file for visual inspection and
// asserts the skeleton (sidebar, cards, feed, footer) is present.
func TestFrameSnapshot(t *testing.T) {
	app := newTestApp()
	seedDashboard(app)
	app.width, app.height = 110, 30

	frame := app.View()
	for _, want := range []string{"ownship", "Dashboard", "Projects", "Machines", "proxmox-01", "DEPLOYMENT FEED", "#12"} {
		if !strings.Contains(frame, want) {
			t.Errorf("dashboard frame missing %q", want)
		}
	}

	// Projects browse frame with buttons.
	p := newProjects(app).(*browseScreen)
	app.stack = []Screen{p}
	p.loaded = true
	p.list.SetRows([]tableRow{
		{id: "p1", status: "live", cells: []string{"my-api", "live", "cloudflare", "512MB/1v", "antonio/my-api"}},
		{id: "p2", status: "building", cells: []string{"umami", "building", "none", "1024MB/2v", "antonio/umami"}},
	})
	p.syncFocus()
	// Lists stay lean: create is the only list-level button; item actions
	// (deploy, delete…) live on the opened item.
	projectsFrame := app.View()
	for _, want := range []string{"my-api", "New project"} {
		if !strings.Contains(projectsFrame, want) {
			t.Errorf("projects frame missing %q", want)
		}
	}
	if len(p.bar.actions) != 1 || p.bar.actions[0].label != "New project" {
		t.Errorf("projects list should have exactly the New project button, got %v", p.bar.actions)
	}

	// Form frame: the button bar must render as an aligned block.
	form := newForm("New database", []formField{
		{Label: "Name", Placeholder: "app-db"},
		{Label: "Engine (postgres | redis | mysql | mongo)", Value: "postgres"},
		{Label: "Disk (GB)", Value: "5"},
	}, func([]string) tea.Cmd { return nil })
	app.stack = []Screen{form}
	formFrame := app.View()
	for _, want := range []string{"New database", "Cancel", "Submit"} {
		if !strings.Contains(formFrame, want) {
			t.Errorf("form frame missing %q", want)
		}
	}

	if os.Getenv("TUI_SNAPSHOT") != "" {
		_ = os.WriteFile(os.Getenv("TUI_SNAPSHOT")+"/dashboard.frame", []byte(frame), 0o644)
		_ = os.WriteFile(os.Getenv("TUI_SNAPSHOT")+"/projects.frame", []byte(projectsFrame), 0o644)
		_ = os.WriteFile(os.Getenv("TUI_SNAPSHOT")+"/form.frame", []byte(formFrame), 0o644)
	}
}

// TestBrowseFocusFlow drives a screen the way a user would: tab to the
// buttons, press a danger action, land on the confirm modal, esc away.
func TestBrowseFocusFlow(t *testing.T) {
	app := newTestApp()
	s := newBrowse(app, browseConfig{
		title: "T", cols: []string{"A"}, empty: "-",
		load: func() tea.Cmd { return nil },
		actions: []action{
			{label: "Destroy", danger: true, needsRow: true, confirm: "Sure?",
				run: func(*tableRow) tea.Cmd { return nil }},
		},
	})
	s.loaded = true
	s.list.SetRows([]tableRow{{id: "1", cells: []string{"x"}}})
	s.syncFocus()

	if !s.list.focused {
		t.Fatal("list should start focused")
	}
	s.Update(key("tab"))
	if !s.bar.focused || s.list.focused {
		t.Fatal("tab should move focus to the buttons")
	}
	s.Update(keyEnter())
	if s.modal == nil {
		t.Fatal("pressing a danger action should open the confirm modal")
	}
	// Esc closes it without running the action.
	s.Update(keyEsc())
	if s.modal != nil {
		t.Fatal("esc should close the modal")
	}
}

// TestSidebarKeepsFocus: selecting a section must not steal focus from the
// sidebar; → dives into the content.
func TestSidebarKeepsFocus(t *testing.T) {
	app := newTestApp()
	seedDashboard(app)
	app.width, app.height = 100, 30
	app.focus = focusSidebar
	app.navCursor = 1 // Projects

	m, _ := app.Update(keyEnter())
	a := m.(*App)
	if a.focus != focusSidebar {
		t.Fatal("enter on a section must keep focus on the sidebar")
	}
	if a.section != 1 {
		t.Fatalf("section = %d, want 1", a.section)
	}
	m, _ = a.Update(key("right"))
	a = m.(*App)
	if a.focus != focusContent {
		t.Fatal("→ must move focus into the content")
	}
}
