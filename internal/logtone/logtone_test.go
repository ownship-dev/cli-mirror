package logtone

import (
	"encoding/json"
	"os"
	"testing"
)

// A copy of @ownship/core's log-tone-cases.json, which also drives the TS and Swift ports; refresh it on any rule change.
func TestClassifyMatchesSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/log-tone-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Text, Tone string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	names := map[Tone]string{Plain: "plain", Cmd: "cmd", Step: "step", OK: "ok", Warn: "warn", Err: "err", Dim: "dim"}
	for _, c := range cases {
		if got := names[Classify(c.Text)]; got != c.Tone {
			t.Errorf("%q: got %s want %s", c.Text, got, c.Tone)
		}
	}
}

func TestRenderKeepsOwnColours(t *testing.T) {
	in := "\x1b[32mgreen\x1b[0m"
	if got := Render(in, 1); got != in {
		t.Errorf("got %q", got)
	}
}

func TestRenderTrustsSystemLevel(t *testing.T) {
	// Without a colour profile Render is the identity, so assert the chosen tone via the map.
	if systemTone[5] != Warn || systemTone[6] != Err {
		t.Fatal("system levels not mapped")
	}
}
