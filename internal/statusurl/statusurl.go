// Package statusurl holds the status page endpoint for both the CLI and the TUI.
package statusurl

import "os"

// Baked into official builds; OWNSHIP_STATUS_URL is for local development.
var DefaultStatusURL = "https://status.ownship.dev"

func Base() string {
	if env := os.Getenv("OWNSHIP_STATUS_URL"); env != "" {
		return env
	}
	return DefaultStatusURL
}
