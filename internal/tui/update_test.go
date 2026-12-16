package tui

import "testing"

func TestOfferUpdateAddsOneActionAboveLogout(t *testing.T) {
	a := &App{sections: defaultSections()}
	logout := len(a.sections) - 2
	a.navCursor = logout
	a.offerUpdate("1.400")
	a.offerUpdate("1.401")

	if got := a.sections[logout]; got.label != "Update to 1.400" || got.run == nil {
		t.Fatalf("sections[%d] = %q, want the update action", logout, got.label)
	}
	if a.sections[logout+1].label != "Logout" {
		t.Fatalf("Logout should follow the update action, got %q", a.sections[logout+1].label)
	}
	if len(a.sections) != len(defaultSections())+1 {
		t.Fatal("a second offer must not add another item")
	}
	if a.navCursor != logout+1 {
		t.Fatalf("the cursor should stay on Logout, at %d", a.navCursor)
	}
}
