// Package logtone colours log lines by what they say; it mirrors @ownship/core log-tone.ts.
package logtone

import (
	"regexp"

	"github.com/charmbracelet/lipgloss"
)

type Tone int

const (
	Plain Tone = iota
	Cmd
	Step
	OK
	Warn
	Err
	Dim
)

var (
	ansi    = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	colored = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	// "0 errors", "no warnings" and "errors: 0" are good news, not matches.
	negated = regexp.MustCompile(`(?i)\b(0|no|zero|without)\s+(errors?|warnings?|failures?|failed)\b|\b(errors?|warnings?|failures?|failed):?\s*0\b`)

	rules = []struct {
		tone Tone
		re   *regexp.Regexp
	}{
		{Err, regexp.MustCompile(`(?i)^\s*(✗|✘|×)|\b(error|err!|fatal|panic|failed|failure|exception|traceback|unhandled|denied|refused|exit code [1-9])\b`)},
		{Warn, regexp.MustCompile(`(?i)^\s*⚠|\b(warn(ing)?|deprecated|retrying|timeout|slow)\b`)},
		{OK, regexp.MustCompile(`(?i)^\s*(✓|✔|√)|\b(success(fully)?|done|live at|healthy|passed|ready|listening)\b`)},
		{Cmd, regexp.MustCompile(`^\s*[$#>] `)},
		{Step, regexp.MustCompile(`(?i)^\s*(→|➜|==>|-{2,}>|#\d+ |step \d+|\[\d+/\d+\]|>\s)`)},
		{Dim, regexp.MustCompile(`(?i)^\s*(\d{4}-\d\d-\d\d|\d\d:\d\d:\d\d|npm (notice|http)|\[?debug\]?|trace\b)`)},
	}

	styles = map[Tone]lipgloss.Style{
		Cmd:  lipgloss.NewStyle().Bold(true),
		Step: lipgloss.NewStyle().Foreground(lipgloss.Color("#7c7cf4")),
		OK:   lipgloss.NewStyle().Foreground(lipgloss.Color("#34d399")),
		Warn: lipgloss.NewStyle().Foreground(lipgloss.Color("#fbbf24")),
		Err:  lipgloss.NewStyle().Foreground(lipgloss.Color("#f87171")),
		Dim:  lipgloss.NewStyle().Foreground(lipgloss.Color("#8a8a94")),
	}
)

func Strip(s string) string { return ansi.ReplaceAllString(s, "") }

func Classify(text string) Tone {
	t := negated.ReplaceAllString(Strip(text), "")
	for _, r := range rules {
		if r.re.MatchString(t) {
			return r.tone
		}
	}
	return Plain
}

// Platform lines carry their own severity (wire codes 3-6); app output is judged by its text.
var systemTone = map[int]Tone{3: Step, 4: OK, 5: Warn, 6: Err}

// Render tones a line; a line that carries its own colours is left alone.
// stream is the wire code: 2 marks otherwise plain lines as secondary output.
func Render(text string, stream int) string {
	if colored.MatchString(text) {
		return text
	}
	tone, system := systemTone[stream]
	if !system {
		tone = Classify(text)
	}
	if tone == Plain {
		if stream == 2 {
			return styles[Dim].Render(text)
		}
		return text
	}
	return styles[tone].Render(text)
}
