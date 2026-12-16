//go:build windows

package updater

import (
	"fmt"
	"os"
)

const elevateHint = "run it from an elevated terminal, or install the latest release with the installer"

// Windows can rename a running executable but not overwrite it, so the old one moves aside to
// <exe>.old and is removed on the next update.
func swapIn(exe, newPath string) error {
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("move current binary aside: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("replace binary: %w", err)
	}
	return nil
}

func cleanupOld(exe string) { _ = os.Remove(exe + ".old") }
