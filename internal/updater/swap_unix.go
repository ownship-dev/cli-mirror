//go:build !windows

package updater

import (
	"fmt"
	"os"
)

const elevateHint = "re-run with sudo, or reinstall with the install script"

// swapIn replaces exe with newPath, keeping <exe>.bak for rollback. Atomic on one filesystem;
// the running process keeps its old inode.
func swapIn(exe, newPath string) error {
	bak := exe + ".bak"
	if err := copyFile(exe, bak); err != nil {
		return fmt.Errorf("back up current binary: %w", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Remove(bak)
		return fmt.Errorf("replace binary: %w", err)
	}
	return nil
}

func cleanupOld(string) {}
