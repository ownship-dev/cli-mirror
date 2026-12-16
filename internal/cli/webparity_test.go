package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownship/cli/internal/api"
)

func ptr(s string) *string { return &s }

// Mirrors projectBadgeStatus in @ownship/core.
func TestBadgeStatus(t *testing.T) {
	cases := []struct {
		p    api.Project
		want string
	}{
		{api.Project{Status: "live", Activity: ptr("deploying")}, "redeploying"},
		{api.Project{Status: "not_deployed", Activity: ptr("deploying")}, "not_deployed"},
		{api.Project{Status: "live", Activity: ptr("failover")}, "failing over"},
		{api.Project{Status: "sleeping", StoppedOutsideAt: ptr("2026-10-28T10:00:00Z")}, "stopped outside"},
		{api.Project{Status: "live", Monitoring: "down"}, "down"},
		{api.Project{Status: "live", Monitoring: "setting_up"}, "setting up"},
		{api.Project{Status: "live", Monitoring: "unknown"}, "live"},
		{api.Project{Status: "missing", Monitoring: "down"}, "missing"},
	}
	for _, c := range cases {
		if got := c.p.BadgeStatus(); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.p, got, c.want)
		}
	}
}

// The feed stream interleaves named pings with data frames; only the data reaches the caller.
func TestEventsSkipsPings(t *testing.T) {
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("accept = %q", r.Header.Get("Accept"))
		}
		_, _ = io.WriteString(w, "event: ping\ndata: ping\n\nid: 1\ndata: {\"title\":\"Deploy failed\"}\n\n: comment\n\ndata: {\"title\":\"Back up\"}\n\n")
	})
	var got []string
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := client.Events(ctx, "/notifications/feed/stream", func(data []byte) {
		var n api.Notification
		if err := json.Unmarshal(data, &n); err != nil {
			t.Fatalf("frame %q: %v", data, err)
		}
		got = append(got, n.Title)
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "Deploy failed,Back up" {
		t.Fatalf("got %v", got)
	}
}

func TestMachineUsageSumsProjects(t *testing.T) {
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/machines/hl-1/usage":
			_, _ = io.WriteString(w, `{"projects":[{"projectId":"p1","cpuPct":12.5,"memBytes":1048576,"memLimitBytes":4194304}],
				"history":[{"cpuPct":40,"memBytes":2097152}]}`)
		case "/projects":
			_, _ = io.WriteString(w, `[{"id":"p1","name":"api"}]`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	out := captureStdout(t, func() {
		if err := machineUsageCmd(client, &api.Machine{ID: "hl-1"}, nil); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"api", "12.5%", "peak 40.0% CPU"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestAccountEmailsSendsTheChoice(t *testing.T) {
	var sent map[string]any
	client := withServerHandler(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/account/email-preferences" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &sent)
		_, _ = io.WriteString(w, `{"productTips":false}`)
	})
	captureStdout(t, func() {
		if ok, err := accountGrowth(client, "emails", []string{"off"}); !ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	if sent["productTips"] != false {
		t.Fatalf("sent %v", sent)
	}
}

func TestTemplateChangeDescribe(t *testing.T) {
	var cs []api.TemplateChange
	_ = json.Unmarshal([]byte(`[{"kind":"port","from":3000,"to":8080},{"kind":"env","key":"SECRET","change":"added"},
		{"kind":"service","type":"postgres","envKey":"DATABASE_URL"}]`), &cs)
	got := []string{cs[0].Describe(), cs[1].Describe(), cs[2].Describe()}
	want := []string{"Port 3000 → 8080", "New env var SECRET", "New postgres database, linked as DATABASE_URL"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %q, want %q", got[i], want[i])
		}
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	var b strings.Builder
	prev := stdout
	stdout = &b
	defer func() { stdout = prev }()
	fn()
	return b.String()
}

// The feed is { items, unread }, not a bare list.
func TestNotificationsListReadsTheFeedObject(t *testing.T) {
	withServerFunc(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"items":[{"id":"n1","title":"Deploy failed","body":null,"readAt":null,"createdAt":"2026-10-28T10:00:00Z"}],"unread":1}`)
	})
	out := captureStdout(t, func() {
		if err := notificationsCmd(nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "Deploy failed") {
		t.Fatalf("out = %s", out)
	}
}

// withServerFunc is withServer with a handler that answers, for commands that read responses.
func withServerFunc(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ownship"), 0o700); err != nil {
		t.Fatal(err)
	}
	creds, _ := json.Marshal(map[string]string{"api": srv.URL, "token": "t"})
	if err := os.WriteFile(filepath.Join(home, ".ownship", "credentials"), creds, 0o600); err != nil {
		t.Fatal(err)
	}
}
