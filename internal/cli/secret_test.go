package cli

import (
	"bufio"
	"strings"
	"testing"
)

func TestSecretValueFromPipe(t *testing.T) {
	orig := stdin
	stdin = bufio.NewReader(strings.NewReader("old-pass\r\nnew-pass\n"))
	t.Cleanup(func() { stdin = orig })

	cur, err := secretValue(nil, "--current", "Current password")
	if err != nil || cur != "old-pass" {
		t.Fatalf("current = %q, %v", cur, err)
	}
	next, err := newPassword(nil)
	if err != nil || next != "new-pass" {
		t.Fatalf("new = %q, %v", next, err)
	}
	if _, err := readSecret("Password"); err == nil {
		t.Fatal("expected an error once stdin is exhausted")
	}
}

func TestSecretValuePrefersFlag(t *testing.T) {
	v, err := secretValue([]string{"--password=s3cret"}, "--password", "Password")
	if err != nil || v != "s3cret" {
		t.Fatalf("got %q, %v", v, err)
	}
}
