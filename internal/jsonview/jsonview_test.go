package jsonview

import (
	"strings"
	"testing"
)

func TestDecodeKeepsKeyOrder(t *testing.T) {
	v, err := Decode([]byte(`{"zeta":1,"alpha":{"b":true,"a":null},"list":[{"x":"1"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	d := v.(*Doc)
	if strings.Join(d.Keys, ",") != "zeta,alpha,list" {
		t.Fatalf("keys = %v", d.Keys)
	}
	if Cell(d.Get("alpha").(*Doc).Get("b")) != "yes" || d.Str("zeta") != "1" {
		t.Fatalf("cells wrong: %v", d.Vals)
	}
}

// Admin text comes from every tenant, so control characters must not reach the terminal.
func TestRenderSanitizes(t *testing.T) {
	v, _ := Decode([]byte(`{"name":"evil\u001b]52;c;aGk=\u0007","image":"https://x/y.png","rows":[{"a":"\u001bx"}]}`))
	out := Render(v, "")
	if strings.ContainsRune(out, 0x1b) || strings.Contains(out, "y.png") {
		t.Fatalf("out = %q", out)
	}
	if !strings.Contains(out, "ROWS") || !strings.Contains(out, "evil]52;c;aGk=") {
		t.Fatalf("out = %q", out)
	}
}
