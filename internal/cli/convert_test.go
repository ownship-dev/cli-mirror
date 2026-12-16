package cli

import (
	"strings"
	"testing"
)

func TestConvertSummaryNamesWhatIsOwed(t *testing.T) {
	vm, boom := "vm", "disk full"
	retired := "142"
	cases := []struct {
		row  convertRow
		want string
	}{
		{convertRow{Kind: "move", Phase: "done"}, "no convert"},
		{convertRow{Kind: "convert", Phase: "deploying", ConvertToKind: &vm}, "to VM: deploying in the new guest"},
		{convertRow{Kind: "convert", Phase: "failed", ConvertToKind: &vm, Error: &boom, RetiredGuestID: &retired}, "waiting for the agent"},
		{convertRow{Kind: "convert", Phase: "done", ConvertToKind: &vm, RetiredGuestID: &retired, ConvertReport: map[string]struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}{"commit": {OK: false, Error: "busy"}}}, "ownship convert cleanup"},
	}
	for _, c := range cases {
		if got := convertSummary(c.row); !strings.Contains(got, c.want) {
			t.Errorf("summary %q lacks %q", got, c.want)
		}
	}
}
