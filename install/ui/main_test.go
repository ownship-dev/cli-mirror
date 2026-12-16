package main

import (
	"testing"
	"time"
)

func TestOutcomeWaitsForMinBusyAndTheFirstOneWins(t *testing.T) {
	a := newApp()
	a.set(screen{state: stateDone, title: "installed"})
	// The script closing its pipe right after reports a stop; it must not replace the result.
	a.set(screen{state: stateFail, title: "The installer stopped"})
	if s, _ := a.current(); s.state != stateBusy {
		t.Fatalf("outcome shown before minBusy: %+v", s)
	}
	a.started = time.Now().Add(-minBusy)
	if s, _ := a.current(); s.state != stateDone || s.title != "installed" {
		t.Fatalf("got %+v, want the done screen", s)
	}
}

func TestOnlyAnOutcomeCanBeDismissed(t *testing.T) {
	a := newApp()
	a.dismiss()
	if _, quit := a.current(); quit {
		t.Fatal("dismissed mid-install")
	}
	a.started = time.Now().Add(-minBusy)
	a.set(screen{state: stateFail, title: "x"})
	a.dismiss()
	if _, quit := a.current(); !quit {
		t.Fatal("a failure could not be dismissed")
	}
}

func TestDoneClosesItselfButAFailureStays(t *testing.T) {
	a := newApp()
	a.started = time.Now().Add(-minBusy)
	a.set(screen{state: stateFail})
	a.finished = time.Now().Add(-2 * autoClose)
	if _, quit := a.current(); quit {
		t.Fatal("a failure closed itself")
	}
	b := newApp()
	b.started = time.Now().Add(-minBusy)
	b.set(screen{state: stateDone})
	b.finished = time.Now().Add(-autoClose)
	if _, quit := b.current(); !quit {
		t.Fatal("done did not close itself")
	}
}

func TestSubtitleWrapsAndTruncates(t *testing.T) {
	r, err := newRenderer(1)
	if err != nil {
		t.Fatal(err)
	}
	long := "word "
	for i := 0; i < 6; i++ {
		long += long
	}
	lines := r.wrap(r.sub, long, 3)
	if len(lines) != 3 || lines[2][len(lines[2])-len("…"):] != "…" {
		t.Fatalf("got %d lines: %q", len(lines), lines)
	}
	if got := r.wrap(r.sub, "Open a new terminal", 3); len(got) != 1 {
		t.Fatalf("short text wrapped: %q", got)
	}
}
