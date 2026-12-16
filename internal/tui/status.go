package tui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/statusurl"
)

// Unauthenticated: platform health must render even when the control plane is down.
type platformStatusScreen struct {
	payload *statusPayload
	errLine string
	spin    int
	loaded  bool
}

type statusPayload struct {
	Status           string `json:"status"`
	CheckedAt        string `json:"checkedAt"`
	HistoryAvailable bool   `json:"historyAvailable"`
	Modules          []struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		State     string   `json:"state"`
		LatencyMs *int     `json:"latencyMs"`
		Detail    *string  `json:"detail"`
		Uptime90d *float64 `json:"uptime90d"`
	} `json:"modules"`
}

type statusFetchedMsg struct {
	payload *statusPayload
	err     error
}

func newPlatformStatus(_ *App) Screen {
	return &platformStatusScreen{}
}

func (s *platformStatusScreen) Init() tea.Cmd {
	return tea.Batch(fetchPlatformStatus(), tick(10*time.Second))
}

func (s *platformStatusScreen) Title() string   { return "Status" }
func (s *platformStatusScreen) Hints() []string { return []string{"refreshes every 10s"} }

func fetchPlatformStatus() tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Get(strings.TrimRight(statusurl.Base(), "/") + "/api/status.json")
		if err != nil {
			return statusFetchedMsg{err: err}
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return statusFetchedMsg{err: fmt.Errorf("status page returned HTTP %d", resp.StatusCode)}
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return statusFetchedMsg{err: err}
		}
		var payload statusPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			return statusFetchedMsg{err: err}
		}
		return statusFetchedMsg{payload: &payload}
	}
}

func (s *platformStatusScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case statusFetchedMsg:
		s.loaded = true
		if msg.err != nil {
			s.errLine = msg.err.Error()
			return s, nil
		}
		s.errLine = ""
		s.payload = msg.payload
		return s, nil
	case tickMsg:
		s.spin++
		return s, tea.Batch(fetchPlatformStatus(), tick(10*time.Second))
	}
	return s, nil
}

func moduleStateStyle(state string) lipgloss.Style {
	switch state {
	case "operational":
		return lipgloss.NewStyle().Foreground(colOK)
	case "down":
		return lipgloss.NewStyle().Foreground(colDanger)
	default:
		return lipgloss.NewStyle().Foreground(colWarn)
	}
}

func (s *platformStatusScreen) View(width, height int) string {
	if !s.loaded {
		return centered(width, height, spinnerFrame(s.spin)+" "+stMuted.Render("checking platform status…"))
	}
	if s.payload == nil {
		return centered(width, height,
			stDanger.Render("status page unreachable")+"\n"+stMuted.Render(s.errLine))
	}

	overall := map[string]string{
		"starting_up":  "Checking systems…",
		"operational":  "All systems operational",
		"degraded":     "Partial degradation",
		"major_outage": "Major outage",
		"maintenance":  "Scheduled maintenance in progress",
	}[s.payload.Status]
	if overall == "" {
		overall = s.payload.Status
	}
	header := moduleStateStyle(map[string]string{
		"starting_up": "unknown", "operational": "operational", "degraded": "unknown", "major_outage": "down",
		"maintenance": "unknown",
	}[s.payload.Status]).Render("● " + overall)

	rows := make([]string, 0, len(s.payload.Modules)+2)
	for _, m := range s.payload.Modules {
		st := moduleStateStyle(m.State)
		detail := ""
		if m.State != "operational" && m.Detail != nil && *m.Detail != "" {
			detail = stFaint.Render(" · " + *m.Detail)
		}
		latency := ""
		if m.LatencyMs != nil {
			latency = stFaint.Render(fmt.Sprintf("%5d ms", *m.LatencyMs))
		}
		uptime := ""
		if m.Uptime90d != nil {
			uptime = stMuted.Render(fmt.Sprintf("%7.2f%% · 90d", *m.Uptime90d))
		}
		rows = append(rows, fmt.Sprintf("%s %-20s %-14s %s  %s%s",
			st.Render("●"), stRow.Render(m.Name), st.Render(m.State), latency, uptime, detail))
	}
	if !s.payload.HistoryAvailable {
		rows = append(rows, "", lipgloss.NewStyle().Foreground(colWarn).Render("history temporarily unavailable"))
	}
	if s.errLine != "" {
		rows = append(rows, "", stFaint.Render("last refresh failed: "+s.errLine))
	}

	body := joinLines(header, "", strings.Join(rows, "\n"), "", stFaint.Render("source: "+statusurl.Base()))
	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(1, 3).
		Render(body)
	return centered(width, height, panel)
}
