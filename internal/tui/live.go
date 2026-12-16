package tui

import (
	"context"
	"encoding/json"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// The web's presence cadence: a beat every 30s, away after 20 min without input.
const presenceEvery = 30 * time.Second

// The bell reconnects after a dropped stream, slowly enough not to hammer a down api.
const bellRetry = 15 * time.Second

type notifyPushMsg struct{ title, body string }
type unreadMsg int
type presenceTickMsg struct{}
type bellDoneMsg struct{}
type bellRetryMsg struct{}

// liveInit starts the notification bell and, on a browser login, the presence heartbeat.
func (a *App) liveInit() tea.Cmd {
	cmds := []tea.Cmd{a.loadUnread(), a.watchBell()}
	if a.sessionClient() != nil {
		cmds = append(cmds, a.beat(), presenceTick())
	}
	return tea.Batch(cmds...)
}

func presenceTick() tea.Cmd {
	return tea.Tick(presenceEvery, func(time.Time) tea.Msg { return presenceTickMsg{} })
}

// beat reports idle time rather than a timestamp, like the dashboard tab, so a skewed clock
// can't fake activity.
func (a *App) beat() tea.Cmd {
	sc := a.sessionClient()
	if sc == nil {
		return nil
	}
	idle := time.Since(a.lastInput).Milliseconds()
	return func() tea.Msg {
		_ = sc.Post("/presence", map[string]any{"idleMs": max(0, idle)}, nil)
		return nil
	}
}

func (a *App) loadUnread() tea.Cmd {
	client := a.client
	return func() tea.Msg {
		var feed struct {
			Unread int `json:"unread"`
		}
		if err := client.Get("/notifications/feed", &feed); err != nil {
			return nil
		}
		return unreadMsg(feed.Unread)
	}
}

// watchBell holds the feed's SSE stream open and pushes each new notification into the app.
func (a *App) watchBell() tea.Cmd {
	client, p := a.client, a.program
	if p == nil {
		return nil
	}
	return func() tea.Msg {
		_ = client.Events(context.Background(), "/notifications/feed/stream", func(data []byte) {
			var n api.Notification
			if json.Unmarshal(data, &n) == nil && n.Title != "" {
				p.Send(notifyPushMsg{title: n.Title, body: n.Body})
			}
		})
		return bellDoneMsg{}
	}
}

// handleLive covers the app-wide live messages; ok is false for anything else.
func (a *App) handleLive(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case presenceTickMsg:
		return tea.Batch(a.beat(), presenceTick()), true
	case unreadMsg:
		a.unread = int(msg)
		return nil, true
	case notifyPushMsg:
		a.unread++
		a.errLine = ""
		a.statusLine = "● " + truncate(msg.title, 80)
		if a.sections[a.section].label == "Notifications" {
			return func() tea.Msg { return data("reload:Notifications", nil) }, true
		}
		return nil, true
	case bellDoneMsg:
		return tea.Tick(bellRetry, func(time.Time) tea.Msg { return bellRetryMsg{} }), true
	case bellRetryMsg:
		return a.watchBell(), true
	}
	return nil, false
}

// platformRole reads the staff role off the browser session; "" for a --token login or a
// regular user.
func platformRole(sc *api.Client) string {
	if sc == nil {
		return ""
	}
	var s struct {
		User struct {
			PlatformRole string `json:"platformRole"`
		} `json:"user"`
	}
	if err := sc.Get("/api/auth/get-session", &s); err != nil {
		return ""
	}
	if s.User.PlatformRole == "support" || s.User.PlatformRole == "admin" {
		return s.User.PlatformRole
	}
	return ""
}
