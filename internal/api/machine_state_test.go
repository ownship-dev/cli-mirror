package api

import "testing"

// Detach also sets status to offline, so anything rendering Status directly
// tells the user a machine they unpaired is merely down and may come back.
func TestMachineStatusLabel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		h     Machine
		want  string
		isDet bool
	}{
		{"detached reads unpaired, not its offline status", Machine{Status: "offline", DetachedAt: "2026-09-08T10:00:00.000Z"}, "unpaired", true},
		{"a genuinely offline machine still reads offline", Machine{Status: "offline"}, "offline", false},
		{"an online machine is untouched", Machine{Status: "online"}, "online", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.h.StatusLabel(); got != tc.want {
				t.Fatalf("StatusLabel() = %q, want %q", got, tc.want)
			}
			if got := tc.h.IsDetached(); got != tc.isDet {
				t.Fatalf("IsDetached() = %v, want %v", got, tc.isDet)
			}
		})
	}
}
