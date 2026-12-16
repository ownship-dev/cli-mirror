package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ownship/cli/internal/api"
)

// mutate emits doneMsg on success.
func mutate(fn func() error, done tea.Msg) tea.Cmd {
	return func() tea.Msg {
		if err := fn(); err != nil {
			return fail(err)
		}
		return done
	}
}

// stream tails SSE in a goroutine; cancel the context when the screen pops.
func stream(client *api.Client, p *tea.Program, ctx context.Context, path string) {
	err := client.StreamCtx(ctx, path, func(stream int, text string) {
		p.Send(sseLineMsg{stream: stream, text: text})
	})
	// Skip it on a deliberate cancel; that screen is gone.
	if ctx.Err() == nil {
		p.Send(sseDoneMsg{err: err})
	}
}
