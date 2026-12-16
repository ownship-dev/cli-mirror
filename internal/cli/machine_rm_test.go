package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Without destroyWorkloads the route only detaches; guards against the CLI promising a delete
// and sending a detach.
func withServer(t *testing.T, record func(*http.Request)) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if r.Method == http.MethodGet && r.URL.Path == "/machines" {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "hl-1", "name": "prod"}})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ownship"), 0o700); err != nil {
		t.Fatal(err)
	}
	creds, _ := json.Marshal(map[string]string{"api": srv.URL, "token": "t"})
	if err := os.WriteFile(filepath.Join(home, ".ownship", "credentials"), creds, 0o600); err != nil {
		t.Fatal(err)
	}
}

func deleteRequest(t *testing.T, args []string) *http.Request {
	t.Helper()
	var seen *http.Request
	withServer(t, func(r *http.Request) {
		if r.Method == http.MethodDelete {
			seen = r.Clone(r.Context())
		}
	})
	if err := machine(args); err != nil {
		t.Fatalf("machine %v: %v", args, err)
	}
	if seen == nil {
		t.Fatal("no DELETE reached the server")
	}
	return seen
}

func TestMachineRmDetachesByDefault(t *testing.T) {
	req := deleteRequest(t, []string{"rm", "prod", "--yes"})
	if req.URL.Path != "/machines/hl-1" {
		t.Fatalf("path = %q", req.URL.Path)
	}
	if got := req.URL.Query().Get("destroyWorkloads"); got != "" {
		t.Fatalf("default rm must not destroy workloads, got destroyWorkloads=%q", got)
	}
}

func TestMachineRmDestroysWithTheFlag(t *testing.T) {
	req := deleteRequest(t, []string{"rm", "prod", "--destroy-workloads", "--yes"})
	if got := req.URL.Query().Get("destroyWorkloads"); got != "true" {
		t.Fatalf("--destroy-workloads must send destroyWorkloads=true, got %q", got)
	}
}
