package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateProjectBodyInlineComposeNeedsNoRepo(t *testing.T) {
	withServer(t, func(*http.Request) {})
	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "compose.yaml")
	if err := os.WriteFile(file, []byte("services:\n  web:\n    image: nginx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	body, machine, err := createProjectBody(client, []string{"--name", "app", "--machine", "prod",
		"--compose-file", file, "--service", "web", "--engine", "default", "--port", "8080"})
	if err != nil {
		t.Fatal(err)
	}
	if machine != "prod" || body["machineId"] != "hl-1" {
		t.Fatalf("machine not resolved: %v", body)
	}
	compose := body["compose"].(map[string]any)
	if compose["primaryService"] != "web" || compose["inline"] == nil || compose["path"] != nil {
		t.Fatalf("compose = %v", compose)
	}
	if v, ok := body["containerEngine"]; !ok || v != nil {
		t.Fatalf("--engine default must send null, got %v (present=%v)", v, ok)
	}
	if body["port"] != 8080 || body["memoryMb"] != 512 || body["vcpu"] != 1 {
		t.Fatalf("numbers = %v", body)
	}
}

func TestCreateProjectBodyRefusesNoSource(t *testing.T) {
	withServer(t, func(*http.Request) {})
	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := createProjectBody(client, []string{"--name", "app", "--machine", "prod"}); err == nil {
		t.Fatal("a project with no repo, clone URL or inline compose must be refused locally")
	}
	if _, _, err := createProjectBody(client, []string{"--name", "app", "--machine", "prod",
		"--compose", "docker-compose.yml"}); err == nil {
		t.Fatal("compose without --service must be refused")
	}
}

func TestRuntimeFlags(t *testing.T) {
	body := map[string]any{"memoryMb": 512}
	if err := runtimeFlags([]string{"--runtime", "vm", "--vm-image", "debian-12"}, body, true); err != nil {
		t.Fatal(err)
	}
	if body["guestKind"] != "vm" || body["vmImage"] != "debian-12" || body["memoryMb"] != 1024 {
		t.Fatalf("vm body = %v", body)
	}
	body = map[string]any{"memoryMb": 600}
	if err := runtimeFlags([]string{"--runtime", "vm", "--vm-image", "debian-12"}, body, false); err != nil {
		t.Fatal(err)
	}
	if body["memoryMb"] != 600 {
		t.Fatalf("an explicit --memory is the user's: %v", body)
	}
	body = map[string]any{}
	if err := runtimeFlags([]string{"--runtime", "default"}, body, false); err != nil {
		t.Fatal(err)
	}
	if v, ok := body["guestKind"]; !ok || v != nil {
		t.Fatalf("--runtime default must send null, got %v", body)
	}
	for _, bad := range [][]string{
		{"--runtime", "kvm"},
		{"--vm-image", "debian-12"},
		{"--runtime", "lxc", "--vm-image", "debian-12"},
		{"--runtime", "vm"},
	} {
		if err := runtimeFlags(bad, map[string]any{}, false); err == nil {
			t.Fatalf("%v must be refused", bad)
		}
	}
}
