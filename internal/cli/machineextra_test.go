package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/ownship/cli/internal/api"
)

// The private-ingress route replaces the whole setting, so changing one half must resend the other.
func TestMachineIngressKeepsTheOtherHalf(t *testing.T) {
	var sent map[string]any
	withServer(t, func(r *http.Request) {
		if r.Method == http.MethodPatch {
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &sent)
		}
	})
	client, err := newClient()
	if err != nil {
		t.Fatal(err)
	}
	ts := "ts-1"
	lab := &api.Machine{ID: "hl-1", Name: "prod"}
	lab.TailscaleProfileID = &ts
	if err := machineIngress(client, lab, []string{"--lan-domain", "lab.home.arpa"}); err != nil {
		t.Fatal(err)
	}
	if sent["lanDomain"] != "lab.home.arpa" || sent["tailscaleProfileId"] != "ts-1" || sent["lanHttpsPort"] != float64(443) {
		t.Fatalf("sent %v", sent)
	}
}

func TestDatabasesPositionalIgnoresBoolFlags(t *testing.T) {
	ids := positional(withoutBools([]string{"db1", "--read-only", "select 1"}, "--read-only"))
	if len(ids) != 2 || ids[1] != "select 1" {
		t.Fatalf("ids = %v", ids)
	}
}
