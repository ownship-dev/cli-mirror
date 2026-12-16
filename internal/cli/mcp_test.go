package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

type fakePoster struct {
	status int
	body   string
	err    error
	sent   []string
}

func (f *fakePoster) PostRaw(_ string, body []byte, _ string) (int, []byte, error) {
	f.sent = append(f.sent, string(body))
	return f.status, []byte(f.body), f.err
}

func TestBridgeRelaysResponsesOnePerLine(t *testing.T) {
	f := &fakePoster{status: 200, body: `{"jsonrpc":"2.0","id":1,"result":{}}`}
	var out bytes.Buffer
	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/list\"}\n\n")
	if err := bridgeMCP(f, in, &out); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || out.String() != "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n" {
		t.Fatalf("sent %v, out %q", f.sent, out.String())
	}
}

func TestBridgeSkipsNotificationAcks(t *testing.T) {
	f := &fakePoster{status: 202}
	var out bytes.Buffer
	if err := bridgeMCP(f, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("relayed %q for a notification", out.String())
	}
}

// A 401 or a dead network must reach the client as a JSON-RPC error with its own id.
func TestBridgeTurnsTransportFailuresIntoRPCErrors(t *testing.T) {
	for _, f := range []*fakePoster{{status: 401, body: "missing or invalid session"}, {err: errors.New("dial tcp: refused")}} {
		var out bytes.Buffer
		if err := bridgeMCP(f, strings.NewReader(`{"jsonrpc":"2.0","id":"a7","method":"tools/list"}`+"\n"), &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `"id":"a7"`) || !strings.Contains(out.String(), `"error"`) {
			t.Fatalf("got %q", out.String())
		}
	}
}
