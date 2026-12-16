package cli

import (
	"github.com/ownship/cli/internal/config"
	"github.com/ownship/cli/internal/termsession"
)

// terminalCmd opens an interactive shell in the linked project's container.
func terminalCmd() error {
	client, projectID, err := linked()
	if err != nil {
		return err
	}
	creds, err := config.LoadCredentials()
	if err != nil {
		return err
	}
	return termsession.Run(client, creds.API, projectID)
}
