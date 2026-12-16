package cli

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/ownship/cli/internal/api"
)

func TestAuditQueryMapsFlagsToFilters(t *testing.T) {
	q, err := url.ParseQuery(auditQuery([]string{"--method", "DELETE", "--route", "/projects", "--actor-type", "api_key"})[1:])
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("method") != "DELETE" || q.Get("route") != "/projects" || q.Get("actorType") != "api_key" {
		t.Fatalf("query = %v", q)
	}
	if auditQuery(nil) != "" {
		t.Fatal("no flags must leave the keyset route untouched")
	}
}

func withServerHandler(t *testing.T, h http.HandlerFunc) *api.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return api.New(srv.URL, "t")
}

// Community templates are written by other orgs, so their text must not reach the terminal raw.
func TestSafeTextDropsEscapes(t *testing.T) {
	got := safeText("evil\x1b]52;c;aGk=\x07name\r\nok\tx")
	if got != "evil]52;c;aGk=name\nok\tx" {
		t.Fatalf("got %q", got)
	}
}
