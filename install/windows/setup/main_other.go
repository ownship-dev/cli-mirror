//go:build !windows

// Command setup is the Ownship CLI installer for Windows: one small window, no wizard.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "the Ownship CLI setup runs on Windows")
	os.Exit(1)
}
