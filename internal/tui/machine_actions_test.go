package tui

import (
	"strings"
	"testing"

	"github.com/ownship/cli/internal/api"
)

// An unpaired machine has no agent, so "destroy its containers" is a promise
// nothing can keep, and unpairing again only re-stamps detached_at.
func TestMachineRemoveActions(t *testing.T) {
	attached := machineRemoveActions(api.Machine{ID: "hl-1"}, nil)
	if len(attached) != 2 || attached[0].label != "Unpair" || attached[1].label != "Delete + destroy" {
		t.Fatalf("attached actions = %v, want Unpair + Delete + destroy", labels(attached))
	}

	detached := machineRemoveActions(api.Machine{ID: "hl-1", DetachedAt: "2026-09-08T10:00:00.000Z"}, nil)
	if len(detached) != 1 || detached[0].label != "Delete permanently" {
		t.Fatalf("detached actions = %v, want only Delete permanently", labels(detached))
	}
	if strings.Contains(detached[0].confirm, "destroy") {
		t.Fatalf("detached confirmation promises a destroy: %q", detached[0].confirm)
	}
	if !strings.Contains(detached[0].confirm, "Nothing on the machine is torn down") {
		t.Fatalf("detached confirmation does not say what actually happens: %q", detached[0].confirm)
	}
}

func labels(as []action) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.label
	}
	return out
}
