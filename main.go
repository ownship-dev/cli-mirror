// Command ownship is the CLI for Ownship: log in, link a project, deploy and tail logs.
package main

import (
	"fmt"
	"os"

	"github.com/ownship/cli/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ownship: "+err.Error())
		os.Exit(1)
	}
}
