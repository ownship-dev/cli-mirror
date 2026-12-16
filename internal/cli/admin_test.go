package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The org machine actions are reused under /admin/machines/:id, the route staff can reach.
func TestAdminMachineRewritesToTheAdminMount(t *testing.T) {
	var paths []string
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/admin/machines/m1/view":
			_, _ = io.WriteString(w, `{"orgId":"o1","machine":{"id":"m1","name":"lab"},"projects":[]}`)
		case "/admin/machines/m1/hardware":
			_, _ = io.WriteString(w, `{"report":null}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	captureStdout(t, func() {
		if err := adminMachine(client, []string{"m1", "hardware"}); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Join(paths, ",") != "GET /admin/machines/m1/view,GET /admin/machines/m1/hardware" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestAdminOrgPlanBody(t *testing.T) {
	var sent map[string]any
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/orgs/o1/plan" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &sent)
	})
	captureStdout(t, func() {
		if err := adminOrgs(client, []string{"plan", "o1", "--plan", "team", "--seats", "5"}); err != nil {
			t.Fatal(err)
		}
	})
	if sent["plan"] != "team" || sent["seats"] != float64(5) {
		t.Fatalf("sent %v", sent)
	}
	if v, ok := sent["expiresAt"]; !ok || v != nil {
		t.Fatalf("no --until must send a permanent (null) grant, got %v", v)
	}
}

func TestAdminListReadsPages(t *testing.T) {
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "2" || r.URL.Query().Get("q") != "acme" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"items":[{"name":"Acme","slug":"acme","plan":"pro","id":"o1"}],"total":51,"page":2,"pageSize":50}`)
	})
	out := captureStdout(t, func() {
		if err := adminOrgs(client, []string{"--q", "acme", "--page", "2"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Acme") || !strings.Contains(out, "page 2 · 51 total") {
		t.Fatalf("out = %s", out)
	}
}
