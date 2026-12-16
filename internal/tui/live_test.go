package tui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ownship/cli/internal/api"
)

func TestBellCountsPushesAndShowsThem(t *testing.T) {
	app := newTestApp()
	app.stack = []Screen{newDashboard(app)}
	app.Update(unreadMsg(2))
	app.Update(notifyPushMsg{title: "Deploy failed: api"})
	if app.unread != 3 || !strings.Contains(app.statusLine, "Deploy failed: api") {
		t.Fatalf("unread=%d status=%q", app.unread, app.statusLine)
	}
	app.width, app.height = 110, 34
	if !strings.Contains(app.View(), "Notifications 3") {
		t.Fatal("the sidebar does not show the unread count")
	}
}

func TestAdminSectionSitsAboveStatus(t *testing.T) {
	got := []string{}
	for _, s := range withAdminSection(defaultSections()) {
		got = append(got, s.label)
	}
	joined := strings.Join(got, ",")
	if !strings.Contains(joined, "Admin,Status") {
		t.Fatalf("sections = %s", joined)
	}
	if strings.Contains(strings.Join(labelsOf(defaultSections()), ","), "Admin") {
		t.Fatal("a regular user must not see the admin panel")
	}
}

func labelsOf(ss []navSection) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.label
	}
	return out
}

// A form opened from a detail view returns to the list in one go, and only on success.
func TestPopNPopsSeveralScreens(t *testing.T) {
	app := newTestApp()
	app.stack = []Screen{newInfoScreen("a"), newInfoScreen("b"), newInfoScreen("c")}
	app.Update(popNMsg(2))
	if len(app.stack) != 1 || app.top().Title() != "a" {
		t.Fatalf("stack = %d, top %q", len(app.stack), app.top().Title())
	}
	app.Update(popNMsg(5))
	if len(app.stack) != 1 {
		t.Fatal("the root screen must never be popped")
	}
}

// commandForm hands the form's values to the shared command runner, then leaves the form.
func TestCommandFormRunsTheCommand(t *testing.T) {
	var got []string
	var gotProject string
	RunCommand = func(projectID string, args []string) (string, error) {
		gotProject, got = projectID, args
		return "Failover set.\n", nil
	}
	t.Cleanup(func() { RunCommand = nil })
	msg := commandForm("Failover", "p1", []formField{{Label: "Standby"}, {Label: "After"}},
		func(v []string) ([]string, error) {
			return flagsFrom([]string{"failover", "set"}, "--standby", v[0], "--after", v[1]), nil
		})()
	form := msg.(pushMsg).screen.(*formScreen)
	form.inputs[0].SetValue("nuc")
	cmd := form.submit(form.values())
	seq := cmd()
	if strings.Join(got, " ") != "failover set --standby nuc" || gotProject != "p1" {
		t.Fatalf("ran %v for %q (blank flags must be dropped)", got, gotProject)
	}
	if seq == nil {
		t.Fatal("no follow-up after the command")
	}
}

// Staff drive another org's machine through /admin/machines/:id; the org route would 404.
func TestAdminMachineGoesThroughTheAdminMount(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/admin/machines/m1/view" {
			_ = json.NewEncoder(w).Encode(map[string]any{"machine": map[string]any{"id": "m1", "name": "lab"}})
			return
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	app := newTestApp()
	sc := api.New(srv.URL, "s")
	msg := openAdminMachine(app, sc, "m1")()
	screen := msg.(pushMsg).screen.(*detailScreen)
	for _, a := range screen.bar.actions {
		if a.label == "Resync" {
			a.run(nil)()
		}
	}
	if strings.Join(paths, ",") != "/admin/machines/m1/view,/admin/machines/m1/resync" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestStatusColorMutesACancelledDeploy(t *testing.T) {
	if statusColor("cancelled").Render("x") != stMuted.Render("x") {
		t.Fatal("cancelled must read as muted, not as a failure or in progress")
	}
}
