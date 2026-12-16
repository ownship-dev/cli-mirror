// Command setup is the Ownship CLI installer for Windows: one small window that installs for the
// current user, shows that it is working, then says it is done. No wizard and no administrator.
package main

import (
	"os"
	"runtime"
	"time"
)

// A window and its message loop must stay on the OS thread that created them.
func init() { runtime.LockOSThread() }

// Set by the Makefile.
var version = "dev"

// Long enough to read "Installing"; the work itself takes a moment.
const minBusy = 1800 * time.Millisecond

func main() {
	if isUninstaller {
		run(screen{title: "Removing ownship", subtitle: "Taking the CLI off this computer…"}, uninstall,
			screen{title: "ownship was removed", subtitle: "Its folder and your PATH entry are gone."})
		scheduleSelfDelete()
		return
	}
	run(screen{title: "Installing ownship", subtitle: "Setting up the CLI for your account…"}, install,
		screen{title: "ownship is installed", subtitle: "Open a new terminal and run  ownship login"})
	os.Exit(0)
}

// run shows the window while work runs in the background, then the outcome until dismissed.
func run(busy screen, work func() error, done screen) {
	w := newWindow(busy)
	go func() {
		start := time.Now()
		err := work()
		if wait := minBusy - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
		if err != nil {
			w.finish(stateError, screen{title: "Something went wrong", subtitle: err.Error()})
			return
		}
		w.finish(stateDone, done)
	}()
	w.loop()
}
