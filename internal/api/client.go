// Package api is a thin REST + SSE client for the Ownship control plane.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxLogLineBytes lifts bufio.Scanner's 64KiB default so a long log line doesn't truncate
// the stream.
const maxLogLineBytes = 10 * 1024 * 1024

// requestTimeout bounds REST calls; streams are excluded, since they tail as long as the
// caller keeps them open.
const requestTimeout = 10 * time.Second

type Client struct {
	base  string
	token string
	http  *http.Client
	// Maps a path before sending; the admin panel reuses org commands under /admin.
	rewrite func(string) string
}

// APIError carries the HTTP status, so callers branch with errors.As rather than on text.
type APIError struct {
	StatusCode int
	Method     string
	Path       string
	Status     string
	Body       string
	// From a DomainErrorFilter body; empty otherwise.
	Code      string
	Message   string
	UpgradeTo string
}

// CodePlanLimit is the 402 for an action the plan doesn't include.
const CodePlanLimit = "PLAN_LIMIT"

func (e *APIError) Error() string {
	// Domain error messages are written for people; the raw form is for everything else.
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("%s %s: %s: %s", e.Method, e.Path, e.Status, e.Body)
}

// IsPlanLimit reports a plan refusal and the plan that lifts it.
func IsPlanLimit(err error) (string, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == CodePlanLimit {
		return apiErr.UpgradeTo, true
	}
	return "", false
}

func newAPIError(method, path string, resp *http.Response, body []byte) *APIError {
	e := &APIError{
		StatusCode: resp.StatusCode,
		Method:     method,
		Path:       path,
		Status:     resp.Status,
		Body:       strings.TrimSpace(string(body)),
	}
	var domain struct {
		Error     string  `json:"error"`
		Message   any     `json:"message"`
		UpgradeTo *string `json:"upgradeTo"`
	}
	if json.Unmarshal(body, &domain) == nil {
		// A string message with a code is a DomainError; Nest validation sends a list.
		if msg, ok := domain.Message.(string); ok && domain.Error != "" && strings.ToUpper(domain.Error) == domain.Error {
			e.Code, e.Message = domain.Error, msg
			if domain.UpgradeTo != nil {
				e.UpgradeTo = *domain.UpgradeTo
			}
		}
	}
	return e
}

func New(base, token string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{}}
}

// WithRewrite returns a copy of c that sends every path through f first.
func (c *Client) WithRewrite(f func(string) string) *Client {
	cp := *c
	cp.rewrite = f
	return &cp
}

func (c *Client) url(path string) string {
	if c.rewrite != nil {
		path = c.rewrite(path)
	}
	return c.base + path
}

// do sends an authenticated request and decodes JSON into out (nil discards it).
func (c *Client) do(method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.url(path), reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(resp.Body)
		return newAPIError(method, path, resp, msg)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) Get(path string, out any) error { return c.do(http.MethodGet, path, nil, out) }

// GetRaw returns the raw body, for non-JSON downloads.
func (c *Client) GetRaw(path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(path), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, newAPIError(http.MethodGet, path, resp, body)
	}
	return body, nil
}

// PostRaw sends pre-encoded JSON for callers relaying a protocol (the MCP bridge).
func (c *Client) PostRaw(path string, body []byte, accept string) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(path), bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

func (c *Client) Post(path string, body, out any) error {
	return c.do(http.MethodPost, path, body, out)
}
func (c *Client) Put(path string, body, out any) error {
	return c.do(http.MethodPut, path, body, out)
}
func (c *Client) Patch(path string, body any) error {
	return c.do(http.MethodPatch, path, body, nil)
}
func (c *Client) Delete(path string) error { return c.do(http.MethodDelete, path, nil, nil) }

type logLine struct {
	Stream int    `json:"stream"`
	Text   string `json:"text"`
}

// Stream calls onLine for each SSE log record until the stream closes.
func (c *Client) Stream(path string, onLine func(stream int, text string)) error {
	return c.StreamCtx(context.Background(), path, onLine)
}

// StreamCtx adds cancellation, so the TUI can stop a tail.
func (c *Client) StreamCtx(ctx context.Context, path string, onLine func(stream int, text string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(resp.Body)
		return newAPIError(http.MethodGet, path, resp, msg)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLogLineBytes)
	for scanner.Scan() {
		line := scanner.Text()
		payload, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		// Archived replay arrives as one array, the live tail as bare frames.
		var recs []logLine
		raw := []byte(strings.TrimSpace(payload))
		if err := json.Unmarshal(raw, &recs); err != nil {
			var one logLine
			if err := json.Unmarshal(raw, &one); err != nil {
				continue
			}
			recs = []logLine{one}
		}
		for _, rec := range recs {
			onLine(rec.Stream, rec.Text)
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return fmt.Errorf("log stream ended: a single line exceeded the %d MB limit", maxLogLineBytes/(1024*1024))
		}
		return err
	}
	return nil
}

// Events calls onData with each unnamed SSE frame's data until ctx ends or the stream closes;
// named frames (the server's pings) are skipped.
func (c *Client) Events(ctx context.Context, path string, onData func(data []byte)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(resp.Body)
		return newAPIError(http.MethodGet, path, resp, msg)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLogLineBytes)
	named := false
	var data []string
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if !named && len(data) > 0 {
				onData([]byte(strings.Join(data, "\n")))
			}
			named, data = false, nil
		case strings.HasPrefix(line, "event:"):
			named = strings.TrimSpace(strings.TrimPrefix(line, "event:")) != "message"
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil
	}
	return scanner.Err()
}
