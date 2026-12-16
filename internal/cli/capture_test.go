package cli

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// The TUI runs commands for the project on screen, not the directory's link, and gets their output.
func TestCaptureActsOnTheGivenProject(t *testing.T) {
	var path string
	withServerFunc(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	text, err := Capture("p9", []string{"sleep"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "POST /projects/p9/sleep" || !strings.Contains(text, "Sleeping") {
		t.Fatalf("path %q, output %q", path, text)
	}
	if linkOverride != "" || capturing || stdout == nil {
		t.Fatal("Capture must restore the CLI's own state")
	}
}

// A prompt would read the terminal the TUI owns, so it is refused instead.
func TestCaptureRefusesPrompts(t *testing.T) {
	withServerFunc(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{}`)
	})
	if _, err := Capture("", []string{"support", "reply", "t1"}); !errors.Is(err, errNoPrompt) {
		t.Fatalf("err = %v, want errNoPrompt", err)
	}
}
