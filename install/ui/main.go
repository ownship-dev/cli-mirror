// Command installer-ui is the window the macOS/Linux install scripts show on a desktop. The script
// writes "busy|done|fail<TAB>title<TAB>subtitle" lines to stdin; --probe says if a window can open.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Long enough to read the busy screen even when the work takes a moment.
const minBusy = 1800 * time.Millisecond

// A finished install closes itself; a failure stays until dismissed.
const autoClose = 8 * time.Second

type state int

const (
	stateBusy state = iota
	stateDone
	stateFail
)

type screen struct {
	state           state
	title, subtitle string
}

// app is what a platform window reads on every tick; the stdin reader is its only writer.
type app struct {
	mu       sync.Mutex
	screen   screen
	started  time.Time
	pending  *screen
	finished time.Time
	quit     bool
}

func newApp() *app {
	return &app{screen: screen{state: stateBusy, title: "Installing ownship", subtitle: "Getting ready…"}, started: time.Now()}
}

func (a *app) set(s screen) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// The first outcome wins, even one still held back by minBusy.
	if a.screen.state != stateBusy || a.pending != nil {
		return
	}
	if s.state != stateBusy && time.Since(a.started) < minBusy {
		a.pending = &s
		return
	}
	a.apply(s)
}

func (a *app) apply(s screen) {
	a.screen = s
	if s.state != stateBusy {
		a.finished = time.Now()
	}
}

// current returns the screen to draw and whether the window should close now.
func (a *app) current() (screen, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending != nil && time.Since(a.started) >= minBusy {
		a.apply(*a.pending)
		a.pending = nil
	}
	if a.screen.state == stateDone && time.Since(a.finished) >= autoClose {
		a.quit = true
	}
	return a.screen, a.quit
}

// dismiss closes the window on a click, Enter or the close button, never mid-install.
func (a *app) dismiss() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.screen.state != stateBusy {
		a.quit = true
	}
}

func (a *app) dismissable() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.screen.state != stateBusy
}

func (a *app) read() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		parts := strings.SplitN(in.Text(), "\t", 3)
		if len(parts) < 2 {
			continue
		}
		s := screen{title: parts[1]}
		if len(parts) == 3 {
			s.subtitle = parts[2]
		}
		switch parts[0] {
		case "busy":
			s.state = stateBusy
		case "done":
			s.state = stateDone
		case "fail":
			s.state = stateFail
		default:
			continue
		}
		a.set(s)
	}
	// The script ended without saying how: it failed and printed why in the terminal.
	a.set(screen{state: stateFail, title: "The installer stopped", subtitle: "The terminal says what went wrong."})
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--probe" {
		if err := probe(); err != nil {
			fmt.Fprintln(os.Stderr, "installer-ui:", err)
			os.Exit(1)
		}
		return
	}
	name := "Ownship"
	if len(os.Args) > 2 && os.Args[1] == "--name" {
		name = os.Args[2]
	}
	a := newApp()
	go a.read()
	if err := run(a, name); err != nil {
		fmt.Fprintln(os.Stderr, "installer-ui:", err)
		os.Exit(1)
	}
}
