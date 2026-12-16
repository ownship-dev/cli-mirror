// Package termsession runs a PTY session over the web terminal's WS protocol, authenticated
// by a single-use ticket.
package termsession

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/net/websocket"
	"golang.org/x/term"

	"github.com/ownship/cli/internal/api"
)

// ExecCommand hands the real terminal to the session and resumes the TUI after.
type ExecCommand func() error

func (f ExecCommand) Run() error          { return f() }
func (f ExecCommand) SetStdin(io.Reader)  {}
func (f ExecCommand) SetStdout(io.Writer) {}
func (f ExecCommand) SetStderr(io.Writer) {}

func Run(client *api.Client, apiBase, projectID string) error {
	return run(client, apiBase, "/projects/"+projectID+"/terminal-ticket", "projectId="+projectID)
}

// RunService opens the DB query console (psql/redis-cli/…) of a managed service.
func RunService(client *api.Client, apiBase, serviceID string) error {
	return run(client, apiBase, "/databases/"+serviceID+"/terminal-ticket", "serviceId="+serviceID)
}

func run(client *api.Client, apiBase, ticketPath, targetQuery string) error {
	var ticket struct {
		Ticket string `json:"ticket"`
	}
	if err := client.Post(ticketPath, nil, &ticket); err != nil {
		return err
	}

	wsURL := strings.TrimRight(apiBase, "/")
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/terminal?" + targetQuery + "&ticket=" + ticket.Ticket

	cfg, err := websocket.NewConfig(wsURL, apiBase)
	if err != nil {
		return err
	}
	cfg.Header = http.Header{}
	conn, err := websocket.DialConfig(cfg)
	if err != nil {
		return fmt.Errorf("connect terminal: %w", err)
	}
	defer conn.Close()

	stdinFd := int(os.Stdin.Fd())
	if !term.IsTerminal(stdinFd) {
		return fmt.Errorf("ownship terminal needs an interactive TTY")
	}
	oldState, err := term.MakeRaw(stdinFd)
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(stdinFd, oldState) }()

	sendJSON := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return websocket.Message.Send(conn, string(b))
	}
	sendSize := func() (int, int) {
		cols, rows, err := term.GetSize(stdinFd)
		if err != nil || cols <= 0 {
			return 0, 0
		}
		_ = sendJSON(map[string]any{"t": "r", "cols": cols, "rows": rows})
		return cols, rows
	}
	fmt.Fprint(os.Stderr, "Connected — Ctrl-] to disconnect.\r\n")
	lastCols, lastRows := sendSize()

	done := make(chan error, 2)

	// PTY output → stdout.
	go func() {
		for {
			var data []byte
			if err := websocket.Message.Receive(conn, &data); err != nil {
				done <- nil // remote close ends the session cleanly
				return
			}
			if _, err := os.Stdout.Write(data); err != nil {
				done <- err
				return
			}
		}
	}()

	// stdin → PTY input; Ctrl-] (0x1d) is the local escape hatch.
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				done <- nil
				return
			}
			chunk := buf[:n]
			for _, b := range chunk {
				if b == 0x1d {
					done <- nil
					return
				}
			}
			if err := sendJSON(map[string]any{"t": "i", "d": string(chunk)}); err != nil {
				done <- err
				return
			}
		}
	}()

	// SIGWINCH is unix-only, so a portable 1s poll.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			fmt.Fprint(os.Stderr, "\r\nDisconnected.\r\n")
			return err
		case <-ticker.C:
			if cols, rows, err := term.GetSize(stdinFd); err == nil && (cols != lastCols || rows != lastRows) {
				lastCols, lastRows = cols, rows
				_ = sendJSON(map[string]any{"t": "r", "cols": cols, "rows": rows})
			}
		}
	}
}
