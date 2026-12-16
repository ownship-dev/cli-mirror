package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// mcpPoster lets tests swap the transport.
type mcpPoster interface {
	PostRaw(path string, body []byte, accept string) (int, []byte, error)
}

// mcpCmd bridges a stdio MCP client to the remote /mcp endpoint. Stdout carries only protocol
// frames.
func mcpCmd() error {
	client, err := newClient()
	if err != nil {
		return err
	}
	return bridgeMCP(client, os.Stdin, os.Stdout)
}

func bridgeMCP(client mcpPoster, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 1<<20), 16<<20)
	w := bufio.NewWriter(out)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		status, body, err := client.PostRaw("/mcp", line, "application/json, text/event-stream")
		reply := bytes.TrimSpace(body)
		switch {
		case err != nil:
			reply = rpcError(line, "control plane unreachable: "+err.Error())
		case status >= 400 && !json.Valid(reply):
			reply = rpcError(line, fmt.Sprintf("control plane answered %d: %s", status, strings.TrimSpace(string(body))))
		}
		// Notifications have no id and get a bodiless 202: nothing to relay.
		if len(reply) == 0 {
			continue
		}
		if _, err := w.Write(append(reply, '\n')); err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// rpcError reports a failure in JSON-RPC terms, keeping the request id.
func rpcError(request []byte, message string) []byte {
	var req struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(request, &req)
	if len(req.ID) == 0 {
		fmt.Fprintln(os.Stderr, "ownship mcp:", message)
		return nil
	}
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      req.ID,
		"error":   map[string]any{"code": -32000, "message": message},
	})
	return b
}
