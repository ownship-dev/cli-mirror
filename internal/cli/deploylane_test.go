package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ownship/cli/internal/api"
)

func TestDeployCancelPostsToTheCancelRoute(t *testing.T) {
	var got string
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "cancelling"})
	})
	var out bytes.Buffer
	if err := deployCancel(client, "dep-1", &out); err != nil {
		t.Fatal(err)
	}
	if got != "POST /deployments/dep-1/cancel" {
		t.Fatalf("request = %q", got)
	}
	if !strings.Contains(out.String(), "Cancelling") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestDeployForceCancelNamesTheRollback(t *testing.T) {
	var got string
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "cancelled", "rollbackDeploymentId": "dep-2"})
	})
	var out bytes.Buffer
	if err := deployForceCancel(client, "dep-1", &out); err != nil {
		t.Fatal(err)
	}
	if got != "POST /deployments/dep-1/force-cancel" || !strings.Contains(out.String(), "dep-2") {
		t.Fatalf("request = %q, output = %q", got, out.String())
	}
}

func TestWaitingNoticeNamesTheDeployInTheLane(t *testing.T) {
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "c", "number": 3, "status": "queued", "lane": "waiting"},
			{"id": "b", "number": 2, "status": "building", "lane": "cancellable"},
		})
	})
	d := api.Deployment{ID: "c", ProjectID: "p", Number: 3, Status: "queued", Lane: "waiting"}
	if got := waitingNotice(client, d); got != "Waiting for #2 to finish…" {
		t.Fatalf("notice = %q", got)
	}
	d.Lane = "cancellable"
	if got := waitingNotice(client, d); got != "" {
		t.Fatalf("a dispatched deploy must not wait, got %q", got)
	}
}

func TestWaitingNoticeStaysQuietOnAnIdleProject(t *testing.T) {
	// The create response is always queued; once claimed, its own row reads cancellable.
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "c", "number": 3, "status": "queued", "lane": "cancellable"},
		})
	})
	d := api.Deployment{ID: "c", ProjectID: "p", Number: 3, Status: "queued", Lane: "waiting"}
	if got := waitingNotice(client, d); got != "" {
		t.Fatalf("nothing is ahead of it, got %q", got)
	}
}
