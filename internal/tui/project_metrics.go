package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ownship/cli/internal/api"
)

// metricsScreen is read-only and re-fetches on the parent's tick.
type metricsScreen struct {
	app       *App
	projectID string
	samples   []api.MetricSample
	loaded    bool
	spin      int
}

func newMetricsTab(app *App, projectID string) *metricsScreen {
	return &metricsScreen{app: app, projectID: projectID}
}

func (s *metricsScreen) Title() string   { return "Metrics" }
func (s *metricsScreen) Hints() []string { return []string{"live"} }

func (s *metricsScreen) load() tea.Cmd {
	client, id := s.app.client, s.projectID
	return func() tea.Msg {
		var samples []api.MetricSample
		if err := client.Get("/projects/"+id+"/metrics", &samples); err != nil {
			return fail(err)
		}
		return data("metrics:"+id, samples)
	}
}

func (s *metricsScreen) Init() tea.Cmd { return s.load() }

func (s *metricsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case dataMsg:
		if msg.tag == "metrics:"+s.projectID {
			s.loaded = true
			if samples, ok := msg.data.([]api.MetricSample); ok {
				s.samples = samples
			}
		}
	case tickMsg:
		s.spin++
		return s, s.load()
	}
	return s, nil
}

func (s *metricsScreen) View(width, height int) string {
	if !s.loaded {
		return centered(width, height, spinnerFrame(s.spin)+" "+stMuted.Render("loading metrics…"))
	}
	if len(s.samples) == 0 {
		return "\n" + stMuted.Render("  No metrics yet — the app must be running for samples to arrive.")
	}
	latest := s.samples[len(s.samples)-1]
	memPct := 0.0
	if latest.MemLimitBytes > 0 {
		memPct = float64(latest.MemBytes) / float64(latest.MemLimitBytes) * 100
	}
	cpuSeries := make([]float64, len(s.samples))
	memSeries := make([]float64, len(s.samples))
	for i, sm := range s.samples {
		cpuSeries[i] = sm.CPUPct
		if sm.MemLimitBytes > 0 {
			memSeries[i] = float64(sm.MemBytes) / float64(sm.MemLimitBytes) * 100
		}
	}
	cards := lipgloss.JoinHorizontal(lipgloss.Top,
		statCard("cpu", fmt.Sprintf("%.1f%%", latest.CPUPct), sparkline(cpuSeries)),
		" ",
		statCard("memory", fmt.Sprintf("%.0f%%", memPct),
			fmtBytes(latest.MemBytes)+" / "+fmtBytes(latest.MemLimitBytes)),
		" ",
		statCard("network", "↓ "+fmtBytes(latest.NetRxBytes), "↑ "+fmtBytes(latest.NetTxBytes)),
	)
	foot := stFaint.Render(fmt.Sprintf("  %d sample(s) over the last hour · memory %s", len(s.samples), sparkline(memSeries)))
	return joinLines("", cards, "", foot)
}

// ── shared formatting helpers (TUI) ─────────────────────────────────────────

func fmtBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func sparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	bars := []rune("▁▂▃▄▅▆▇█")
	var maxV float64
	for _, v := range values {
		if v > maxV {
			maxV = v
		}
	}
	if maxV <= 0 {
		maxV = 1
	}
	var b strings.Builder
	for _, v := range values {
		idx := int(v / maxV * float64(len(bars)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(bars) {
			idx = len(bars) - 1
		}
		b.WriteRune(bars[idx])
	}
	return b.String()
}
