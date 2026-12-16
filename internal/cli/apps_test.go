package cli

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every Deploy app command must be one dispatch knows, or `ownship deploy <it>` would fail.
func TestDeployAppCommandsAreDispatched(t *testing.T) {
	src, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, m := range regexp.MustCompile(`case ((?:"[a-z-]+",? ?)+):`).FindAllStringSubmatch(string(src), -1) {
		for _, n := range regexp.MustCompile(`"([a-z-]+)"`).FindAllStringSubmatch(m[1], -1) {
			known[n[1]] = true
		}
	}
	for name := range deployAppCommands {
		if !known[name] {
			t.Errorf("deploy app command %q has no case in dispatch", name)
		}
	}
}

func TestDeployNamespace(t *testing.T) {
	var out bytes.Buffer
	old := stdout
	stdout = &out
	defer func() { stdout = old }()

	if ok, err := appCommand([]string{"help"}); !ok || err != nil {
		t.Fatalf("deploy help: ok=%v err=%v", ok, err)
	}
	if !strings.Contains(out.String(), "logs") || !strings.Contains(out.String(), "projects") {
		t.Errorf("deploy help lists no commands: %s", out.String())
	}
	// The deploy command's own arguments are not app commands.
	for _, args := range [][]string{nil, {"cancel", "x"}, {"--at", "03:00"}, {"login"}} {
		if ok, _ := appCommand(args); ok {
			t.Errorf("%v was routed as an app command", args)
		}
	}
}
