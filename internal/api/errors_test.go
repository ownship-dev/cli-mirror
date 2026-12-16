package api

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func resp(code int) *http.Response {
	return &http.Response{StatusCode: code, Status: fmt.Sprintf("%d %s", code, http.StatusText(code))}
}

// A raw JSON body on stderr is what users saw before; the message is what they need.
func TestDomainErrorReadsAsItsMessage(t *testing.T) {
	body := []byte(`{"error":"PLAN_LIMIT","message":"Machine failover is not included in the Skipper plan. Upgrade to Crew to use it.","upgradeTo":"team"}`)
	err := error(newAPIError(http.MethodPatch, "/projects/x/failover", resp(402), body))
	if err.Error() != "Machine failover is not included in the Skipper plan. Upgrade to Crew to use it." {
		t.Fatalf("Error() = %q", err.Error())
	}
	to, ok := IsPlanLimit(fmt.Errorf("wrapped: %w", err))
	if !ok || to != "team" {
		t.Fatalf("IsPlanLimit = %q, %v", to, ok)
	}
}

func TestNonDomainBodiesKeepTheRawForm(t *testing.T) {
	for _, body := range []string{
		`{"statusCode":400,"message":["must be owner/repo"],"error":"Bad Request"}`,
		`<html>bad gateway</html>`,
	} {
		e := newAPIError(http.MethodPost, "/projects", resp(400), []byte(body))
		if e.Message != "" || e.Code != "" {
			t.Fatalf("parsed %q as a domain error", body)
		}
		if _, ok := IsPlanLimit(e); ok {
			t.Fatalf("%q read as a plan limit", body)
		}
	}
	if _, ok := IsPlanLimit(errors.New("dial tcp: refused")); ok {
		t.Fatal("transport error read as a plan limit")
	}
}
