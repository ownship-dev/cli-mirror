package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/ownship/cli/internal/tui"
)

// stdout is where commands print; Capture swaps it so the TUI can show a command's result.
var stdout io.Writer = os.Stdout

var (
	captureMu sync.Mutex
	// While set, prompts are refused and confirmations pass: the TUI has its own forms and modals.
	capturing bool
	// Stands in for the directory's link, so the TUI can act on the project on screen.
	linkOverride string
)

var errNoPrompt = errors.New("this needs a value the TUI didn't send")

func init() { tui.RunCommand = Capture }

// Capture runs one command and returns what it printed; projectID, when set, is the project
// the linked-project commands act on.
func Capture(projectID string, args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("no command")
	}
	captureMu.Lock()
	defer captureMu.Unlock()
	var b bytes.Buffer
	prevOut, prevLink := stdout, linkOverride
	stdout, capturing, linkOverride = &b, true, projectID
	defer func() { stdout, capturing, linkOverride = prevOut, false, prevLink }()
	err := planHint(dispatch(args))
	return b.String(), err
}
