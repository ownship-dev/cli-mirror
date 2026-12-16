package api

import (
	"encoding/json"
	"testing"
)

func TestProjectTemplateName(t *testing.T) {
	var p Project
	if err := json.Unmarshal([]byte(`{"id":"p","template":{"id":"umami","name":"Umami","source":"official"}}`), &p); err != nil {
		t.Fatal(err)
	}
	if got := p.TemplateName(); got != "Umami" {
		t.Fatalf("TemplateName() = %q, want Umami", got)
	}
	var plain Project
	if err := json.Unmarshal([]byte(`{"id":"p","template":null}`), &plain); err != nil {
		t.Fatal(err)
	}
	if got := plain.TemplateName(); got != "" {
		t.Fatalf("TemplateName() = %q, want empty", got)
	}
}
