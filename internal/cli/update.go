package cli

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"github.com/ownship/cli/internal/updater"
)

// updateCmd needs no login: releases are public and verified against the compiled-in key.
func updateCmd() error {
	ctx := context.Background()
	latest, err := updater.Apply(ctx, Version, runtime.GOOS, runtime.GOARCH)
	if errors.Is(err, updater.ErrNotNewer) {
		fmt.Fprintf(stdout, "ownship %s is the latest version.\n", Version)
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated ownship %s → %s.\n", Version, latest)
	return nil
}
