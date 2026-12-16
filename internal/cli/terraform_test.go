package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestPrintPlanOrdersDestructiveChangesFirst(t *testing.T) {
	var buf bytes.Buffer
	old := stdout
	stdout = &buf
	defer func() { stdout = old }()

	p := &tfPlanSummary{Add: 2, Change: 1, Destroy: 2}
	for _, r := range [][2]string{{"a.new", "create"}, {"b.tweak", "update"}, {"c.gone", "delete"}, {"d.swap", "replace"}} {
		p.Resources = append(p.Resources, struct {
			Address string `json:"address"`
			Type    string `json:"type"`
			Action  string `json:"action"`
		}{Address: r[0], Action: r[1]})
	}
	printPlan(p)
	out := buf.String()
	if !(strings.Index(out, "c.gone") < strings.Index(out, "d.swap") && strings.Index(out, "d.swap") < strings.Index(out, "a.new")) {
		t.Fatalf("destructive changes should come first:\n%s", out)
	}
	if !strings.Contains(out, "-/+ d.swap") || !strings.Contains(out, "Plan: 2 to add, 1 to change, 2 to destroy.") {
		t.Fatalf("unexpected plan output:\n%s", out)
	}
}

func TestRunTitleNamesDestroys(t *testing.T) {
	if got := tfRunTitle(tfRun{Kind: "apply", DestroyPlan: true}); got != "destroy" {
		t.Fatalf("got %q", got)
	}
	if got := tfRunTitle(tfRun{Kind: "plan", DestroyPlan: true}); got != "destroy plan" {
		t.Fatalf("got %q", got)
	}
}

func TestOnOffReadsBothSpellings(t *testing.T) {
	if b, err := onOff([]string{"--auto-apply", "on"}, "--auto-apply"); err != nil || b == nil || !*b {
		t.Fatalf("on: %v %v", b, err)
	}
	if b, err := onOff([]string{"--auto-apply=false"}, "--auto-apply"); err != nil || b == nil || *b {
		t.Fatalf("false: %v %v", b, err)
	}
	if b, _ := onOff(nil, "--auto-apply"); b != nil {
		t.Fatal("absent must stay unset")
	}
	if _, err := onOff([]string{"--auto-apply", "maybe"}, "--auto-apply"); err == nil {
		t.Fatal("maybe must be refused")
	}
}
