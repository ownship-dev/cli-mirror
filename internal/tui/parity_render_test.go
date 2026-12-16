package tui

import (
	"testing"

	"github.com/ownship/cli/internal/api"
)

// TestParityScreensRender renders every parity screen (unloaded) plus its Title/Hints,
// catching layout panics (nil derefs, slice index errors) a headless build can't otherwise surface.
func TestParityScreensRender(t *testing.T) {
	app := newTestApp()
	app.width, app.height = 110, 30

	screens := []Screen{
		newSettingsTab(app, "p1"),
		newProjectGroupsTab(app, "p1"),
		newAlertsTab(app, "p1"),
		newBackupsBrowse(app, "/projects/p1"),
		newUptimeTab(app, "p1"),
		newMetricsTab(app, "p1"),
		newCommandRuns(app, "/projects/p1"),
		newSharedVariablesSection(app),
		newSharedVariableEntries(app, "g1", "shared"),
		newKeychainSection(app),
		newChannelsSection(app),
		newCloudflareKeys(app),
		newRegistryKeys(app),
		newStorageKeys(app),
		newProjectLinks(app, "p1"),
		newLogSearchResults(app, "p1", "error"),
		newVolumeBrowser(app, "p1", "v1", "data"),
		newMachineDisk(app, "h1"),
		newMachineNodes(app, "h1"),
		newGithubScreen(app),
		newInfoScreen("Re-adopt", "run this:", "curl … | sh"),
		newDatabaseLinks(app, "db1"),
		newAccountSection(app),
		newTokensScreen(app, app.client),
		newTeamScreen(app, app.client),
		newRolesScreen(app, app.client),
		newSessionsScreen(app, app.client),
		newSecurityScreen(app, app.client),
	}
	for _, s := range screens {
		app.stack = []Screen{s}
		_ = s.View(100, 26)
		_ = s.Title()
		_ = s.Hints()
		_ = app.View()
	}

	// Detail screens carry the widest button bars now — render them too.
	for _, s := range []Screen{
		newDatabaseDetail(app, api.ManagedService{ID: "db1", Name: "pg", Type: "postgres", Status: "live", Port: 5432}),
		newMachineDetail(app, api.Machine{ID: "h1", Name: "proxmox-01", Status: "online", IsProxmox: true, WorkloadCount: 2}),
	} {
		app.stack = []Screen{s}
		_ = app.View()
	}

	// The project detail with its full tab set — render every tab.
	pd := newProjectDetail(app, api.Project{ID: "p1", Name: "my-api", Status: "live", MemoryMB: 512, Vcpu: 1})
	app.stack = []Screen{pd}
	for i := range projectTabs {
		pd.openTab(i)
		_ = app.View()
	}
}

// TestMetricsRender exercises the metrics view with data (sparklines, byte
// formatting) rather than just the loading state.
func TestMetricsRender(t *testing.T) {
	app := newTestApp()
	app.width, app.height = 110, 30
	m := newMetricsTab(app, "p1")
	m.Update(dataMsg{tag: "metrics:p1", data: []api.MetricSample{
		{CPUPct: 12.5, MemBytes: 128 << 20, MemLimitBytes: 512 << 20, NetRxBytes: 4096, NetTxBytes: 8192},
		{CPUPct: 40.0, MemBytes: 256 << 20, MemLimitBytes: 512 << 20},
	}})
	app.stack = []Screen{m}
	frame := app.View()
	if frame == "" {
		t.Fatal("metrics frame is empty")
	}
}
