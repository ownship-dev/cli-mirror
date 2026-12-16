package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ownship/cli/internal/statusurl"
)

type platformStatus struct {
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

// statusCmd is unauthenticated: the status page must work without the control plane.
func statusCmd(args []string) error {
	base := statusurl.Base()
	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Get(strings.TrimRight(base, "/") + "/api/status.json")
	if err != nil {
		return fmt.Errorf("status page unreachable: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status page returned HTTP %d", resp.StatusCode)
	}

	if hasFlag(args, "--json") {
		fmt.Fprintln(stdout, string(body))
		return nil
	}

	var st platformStatus
	if err := json.Unmarshal(body, &st); err != nil {
		return fmt.Errorf("unexpected status payload: %w", err)
	}

	overall := map[string]string{
		"starting_up":  "checking systems…",
		"operational":  "all systems operational",
		"degraded":     "partial degradation",
		"major_outage": "MAJOR OUTAGE",
		"maintenance":  "scheduled maintenance in progress",
	}[st.Status]
	if overall == "" {
		overall = st.Status
	}
	fmt.Fprintf(stdout, "%s\n\n", overall)

	rows := make([][]string, 0, len(st.Modules))
	for _, m := range st.Modules {
		state := m.State
		if m.State != "operational" && m.Detail != nil && *m.Detail != "" {
			state += " (" + *m.Detail + ")"
		}
		latency := ""
		if m.LatencyMs != nil {
			latency = fmt.Sprintf("%d ms", *m.LatencyMs)
		}
		uptime := ""
		if m.Uptime90d != nil {
			uptime = fmt.Sprintf("%.2f%%", *m.Uptime90d)
		}
		rows = append(rows, []string{m.Name, state, latency, uptime})
	}
	table([]string{"MODULE", "STATE", "LATENCY", "UPTIME 90D"}, rows)

	// Non-operational exits non-zero, for scripts.
	if st.Status != "operational" {
		return fmt.Errorf("platform is %s", strings.ReplaceAll(st.Status, "_", " "))
	}
	return nil
}
